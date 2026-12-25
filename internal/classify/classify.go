// Package classify sorts files into per-format folders under an output root,
// based on their detected magic-byte type (internal/detect) rather than the
// file extension alone. It is the backing logic for the `classify` command:
// it also separates DRM-wrapped documents (DRMONE, Fasoo SecureContainer) into
// their own folders so they are not mistaken for real xlsx/pdf/etc.
//
// Safety: files are moved copy-then-verify. A source file is only deleted
// after its copy in the destination succeeded and the sizes match, so a failed
// classification never loses the original.
package classify

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"narak/internal/detect"
)

// Folder maps a detected type plus extension to the output sub-folder name,
// using the built-in default rules. It is a convenience wrapper around
// FormatRules.Folder. DRM types are split out (X01_drmone/X02_fasoo); the Zip
// (OOXML/ODF) and CFB (OLE2) containers are narrowed by extension where possible.
func Folder(t detect.Type, ext string) string {
	return DefaultFormat().Folder(t, ext)
}

// Move copies the file at src into a Folder-derived destination under outBase,
// verifies the written bytes, then removes the source. It returns the
// destination directory. The original is left untouched on any failure.
// The built-in default rules are used; use MoveR to supply custom rules.
func Move(src, outBase string) (string, error) {
	return MoveR(src, outBase, DefaultRules())
}

// MoveR is Move with explicit classification rules. The destination directory
// is outBase/<OutputRoot>/<folder> (e.g. D:\data\docs/_format/S01_xls).
func MoveR(src, outBase string, r *Rules) (string, error) {
	p, err := detect.ProbeFile(src)
	if err != nil {
		return "", fmt.Errorf("감지 실패 %s: %w", src, err)
	}
	folder := r.Format.FolderFromProbe(p, filepath.Ext(src))
	destDir := filepath.Join(outBase, r.Format.OutputRoot, folder)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("분류 폴더 생성 실패 %s: %w", destDir, err)
	}
	dest := filepath.Join(destDir, filepath.Base(src))
	if err := copyFile(dest, src); err != nil {
		return "", fmt.Errorf("복사 실패 %s -> %s: %w", src, dest, err)
	}
	if err := verifyCopy(dest, src); err != nil {
		return "", fmt.Errorf("복사본 검증 실패(원본 유지) %s: %w", src, err)
	}
	// 복사·검증이 모두 성공한 뒤에만 원본을 지운다.
	if err := os.Remove(src); err != nil {
		return "", fmt.Errorf("원본 제거 실패(복사본은 유지) %s: %w", src, err)
	}
	return destDir, nil
}

// ClassifyDir walks the top level of inDir and moves each regular file into a
// format folder under outBase using the default rules. It runs sequentially.
// See ClassifyDirR.
func ClassifyDir(inDir, outBase string) ([]string, error) {
	return ClassifyDirR(inDir, outBase, DefaultRules(), 1)
}

// ClassifyDirR walks inDir recursively and moves each regular file with the
// given rules, processing up to workers files concurrently. files found in
// subdirectories are collected too, so the unclassified drop folder may nest
// files under per-format subfolders and they are all sorted flatly into the
// format folders under outBase. workers <= 1 falls back to sequential
// processing (one file at a time). It returns one entry per processed file
// and accumulates non-fatal errors in deterministic order. After a fully
// successful run any empty subdirectories left in inDir are pruned.
func ClassifyDirR(inDir, outBase string, r *Rules, workers int) ([]string, error) {
	// 입력 폴더를 재귀 순회해 일반 파일의 상대 경로를 수집한다. 하위 폴더에
	// 있는 파일(예: 00_unclassified/csv/실적.csv)도 분류 대상이 된다.
	var files []string
	err := filepath.WalkDir(inDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // 심볼릭 링크·특수 파일은 건너뛴다
		}
		rel, rerr := filepath.Rel(inDir, path)
		if rerr != nil {
			return rerr
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("입력 폴더 순회 실패 %s: %w", inDir, err)
	}

	var report []string
	if workers <= 1 {
		report, err = classifySeq(files, inDir, outBase, r)
	} else {
		report, err = classifyPar(files, inDir, outBase, r, workers)
	}
	// 전부 이동에 성공했을 때만 빈 하위 폴더를 정리한다(분류 실패 파일이 남아
	// 있으면 유실 위험이 있어 보류). 루트 드롭 폴더 자체는 유지한다.
	if err == nil && len(files) > 0 {
		_ = pruneEmptyDirs(inDir)
	}
	return report, err
}

// pruneEmptyDirs removes every subdirectory of root that became empty, from
// the deepest level up. The root directory itself is preserved.
func pruneEmptyDirs(root string) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// 깊은 폴더를 먼저 지워야 부모가 비었을 때 함께 정리된다.
	for i := len(dirs) - 1; i >= 0; i-- {
		ents, err := os.ReadDir(dirs[i])
		if err != nil || len(ents) > 0 {
			continue // 비어 있지 않으면 유지
		}
		if err := os.Remove(dirs[i]); err != nil {
			return err
		}
	}
	return nil
}

// classifySeq 는 단일 루프로 파일을 하나씩 분류한다(순차, 원래 동작).
func classifySeq(files []string, inDir, outBase string, r *Rules) ([]string, error) {
	report := make([]string, 0, len(files))
	var errs []error
	for _, name := range files {
		src := filepath.Join(inDir, name)
		if _, err := MoveR(src, outBase, r); err != nil {
			errs = append(errs, err)
			continue
		}
		report = append(report, name)
	}
	return report, errorsJoin(errs)
}

// classifyPar 는 최대 workers 개의 고루틴으로 파일을 병렬 분류한다.
// 각 워커는 기존 MoveR(복사→검증→안전이동)를 호출하므로 안전 규칙을 그대로
// 지킨다. 목적지 폴더(_format/<folder>)가 파일별로 분리되어 경쟁이 없다.
// 결과는 입력 순서에 맞춰 결정적으로 정렬한다.
func classifyPar(files []string, inDir, outBase string, r *Rules, workers int) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	// 워커 수를 파일 수 이하로, 그리고 최소 1로 강제한다.
	if workers > len(files) {
		workers = len(files)
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan classifyJob)
	results := make(chan classifyRes, len(files))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				res := classifyRes{idx: j.idx}
				src := filepath.Join(inDir, j.name)
				if _, err := MoveR(src, outBase, r); err != nil {
					res.err = err
				} else {
					res.name = j.name
				}
				results <- res
			}
		}()
	}
	for i, name := range files {
		jobs <- classifyJob{idx: i, name: name}
	}
	close(jobs)
	wg.Wait()
	close(results)

	// 결과를 입력 순서(index) 기준으로 정렬해 결정적으로 조립한다.
	buf := make([]classifyRes, len(files))
	for res := range results {
		buf[res.idx] = res
	}
	report := make([]string, 0, len(files))
	var errs []error
	for _, res := range buf {
		if res.err != nil {
			errs = append(errs, res.err)
			continue
		}
		report = append(report, res.name)
	}
	return report, errorsJoin(errs)
}

// classifyJob 은 워커 풀에 투입되는 분류 작업(파일) 하나를 나타낸다.
// idx 는 입력 순서를 보존해 결과를 결정적으로 정렬하는 데 쓴다.
type classifyJob struct {
	idx  int
	name string
}

// classifyRes 는 워커가 완료한 분류 결과 하나를 나타낸다.
type classifyRes struct {
	idx  int
	name string
	err  error
}

// copyFile copies src to dst, truncating/creating dst first.
func copyFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// verifyCopy checks that dst exists and its size equals src's.
func verifyCopy(dst, src string) error {
	a, err := os.Stat(src)
	if err != nil {
		return err
	}
	b, err := os.Stat(dst)
	if err != nil {
		return err
	}
	if a.Size() != b.Size() {
		return fmt.Errorf("크기 불일치 src=%d dst=%d", a.Size(), b.Size())
	}
	return nil
}

// errorsJoin returns nil for an empty slice, otherwise an error that
// concatenates every message on its own line.
func errorsJoin(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	var sb strings.Builder
	for i, e := range errs {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(e.Error())
	}
	return fmt.Errorf("%s", sb.String())
}
