package classify

import (
	"encoding/json"
	"os"
	"strings"

	"narak/internal/detect"
)

// Rules 은 파일 분류 규칙을 외부 데이터(JSON)로 표현한다.
// 폐쇄망(에어갭) 환경을 고려해 표준 라이브러리(encoding/json)만 사용한다.
// rules.json 이 없거나 깨지면 DefaultRules() 를 기본값으로 쓴다.
//
// 구조:
//
//	{ "format": {
//	    "unclassified": "00_unclassified",  // 미분류 폴더명 (최상단 고정)
//	    "outputRoot":   "_format",          // 포맷 폴더들을 담는 루트
//	    "drmFolders": { "drmone": "X01_drmone", "fasoo": "X02_fasoo" },
//	    "folders":      { ".xls": "S01_xls", ".xlsx": "S02_xlsx", ... },
//	    "fallbacks":    { "zip": "A01_zip", "cfb": "A02_cfb", "other": "90_other" }
//	} }
//
// - DRM(drmFolders) 은 확장자와 무관하게 매직바이트 타입으로 결정한다.
// - folders 는 확장자 키로 포맷 폴더명을 매핑한다.
// - fallbacks 는 매핑에 없는 타입/확장자에 대한 보헙 폴더명이다.
// 추후 내용 분류는 JSON 에 "content" 섹션을 추가해 확장한다(구조 변경 없음).
type Rules struct {
	Format FormatRules `json:"format"`
}

// FormatRules 는 포맷 축 분류 규칙이다.
type FormatRules struct {
	Unclassified string            `json:"unclassified"` // 미분류 폴더명
	OutputRoot   string            `json:"outputRoot"`   // 포맷 폴더 루트
	DRMFolders   map[string]string `json:"drmFolders"`   // DRM 타입명 -> 폴더명
	Folders      map[string]string `json:"folders"`      // 확장자 -> 폴더명
	Fallbacks    map[string]string `json:"fallbacks"`    // 보험 폴더명
}

// DefaultRules 는 외부 fallback 이 없을 때 쓰는 내장 기본 규칙이다.
// 폴더명 규칙: 접두어 알파벳 = 계열, 번호 2자리 = 포맷 (D/S/P/F/T/I/A/X).
func DefaultRules() *Rules {
	return &Rules{Format: FormatRules{
		Unclassified: "00_unclassified",
		OutputRoot:   "_format",
		DRMFolders: map[string]string{
			"drmone":    "X01_drmone",
			"fasoo-drm": "X02_fasoo",
		},
		Folders: map[string]string{
			// S = 스프레드시트
			".xls": "S01_xls", ".xlsx": "S02_xlsx", ".xlsm": "S03_xlsm",
			".csv": "S04_csv", ".ods": "S05_ods",
			// D = 문서·워드
			".doc": "D01_doc", ".docx": "D02_docx", ".docm": "D03_docm",
			".hwp": "D04_hwp", ".hwpx": "D05_hwpx", ".rtf": "D06_rtf", ".odt": "D07_odt",
			".hml": "D08_hwpml", // HWPML(한글 XML 단일 파일)
			// P = 프레젠테이션
			".ppt": "P01_ppt", ".pptx": "P02_pptx", ".pptm": "P03_pptm", ".odp": "P04_odp",
			// F = PDF·전자문서
			".pdf": "F01_pdf",
			// T = 텍스트·웹 (xml/hml 은 XML 계열)
			".txt": "T01_txt", ".md": "T02_md", ".mht": "T03_mht",
			".html": "T04_html", ".sh": "T05_sh", ".xml": "T06_xml", ".eml": "T07_eml",
			// I = 이미지
			".png": "I01_png", ".jpg": "I02_jpg", ".jpeg": "I02_jpg",
			".gif": "I03_gif", ".webp": "I04_webp", ".bmp": "I05_bmp",
			".tif": "I06_tiff", ".tiff": "I06_tiff",
		},
		Fallbacks: map[string]string{
			"zip": "A01_zip", "cfb": "A02_cfb", "image": "I99_image", "other": "90_other",
		},
	}}
}

// DefaultFormat 은 DefaultRules().Format 응 축약 헬퍼다.
func DefaultFormat() FormatRules { return DefaultRules().Format }

// LoadRules 는 path 의 JSON 규칙을 읽어 파싱한다. 파일이 없거나 파싱에
// 실패하면 오류를 돌려주되, caller 가 DefaultRules() 로 대체할 수 있게 한다.
// 빈 필드는 기본값으로 채운다.
func LoadRules(path string) (*Rules, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := &Rules{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	fillDefault(r)
	return r, nil
}

// LoadRulesOrFallback 은 LoadRules 의 편의 버전으로, 실패 시 DefaultRules()
// 를 돌려준다. 경로가 비어 있으면 항상 기본값을 쓴다.
func LoadRulesOrFallback(path string) *Rules {
	if path == "" {
		return DefaultRules()
	}
	r, err := LoadRules(path)
	if err != nil {
		return DefaultRules()
	}
	return r
}

// fillDefault 는 비어 있는 필드를 기본값으로 보정한다.
func fillDefault(r *Rules) {
	def := DefaultRules()
	if r.Format.Unclassified == "" {
		r.Format.Unclassified = def.Format.Unclassified
	}
	if r.Format.OutputRoot == "" {
		r.Format.OutputRoot = def.Format.OutputRoot
	}
	if len(r.Format.DRMFolders) == 0 {
		r.Format.DRMFolders = def.Format.DRMFolders
	}
	if len(r.Format.Folders) == 0 {
		r.Format.Folders = def.Format.Folders
	}
	if len(r.Format.Fallbacks) == 0 {
		r.Format.Fallbacks = def.Format.Fallbacks
	}
}

// FolderFromProbe 는 내용 기반 감지 결과(detect.Result)를 우선해 분류 폴더명을 결정한다.
// DRM 은 확장자와 무관하게 매직바이트 타입명으로 매핑하고, 구체적인 문서 포맷이 판별되면
// 파일명 확장자가 달라도 해당 포맷의 정규 확장자 매핑을 우선 적용한다.
func (fr FormatRules) FolderFromProbe(p detect.Result, ext string) string {
	if p.Container == detect.DRMONE || p.Container == detect.FasooDRM {
		return fr.Folder(p.Container, ext)
	}
	switch p.Format {
	case detect.FormatUnknown, detect.FormatText, detect.FormatZip, detect.FormatImage, detect.FormatGzip, detect.FormatDRM:
	default:
		if canon := p.Format.Ext(); canon != "" {
			if f, ok := fr.Folders[normalizeExt(canon)]; ok {
				return f
			}
		}
	}
	return fr.Folder(p.Container, ext)
}

// Folder 는 감지 타입과 확장자로 분류 폴더명을 결정한다.
// DRM 은 확장자와 무관하게 매직바이트 타입명(drmone/fasoo-drm)으로 매핑하고,
// 그 외는 확장자 -> folders 매핑을 우선하되, 없으면 타입별 fallbacks, 마지막으로
// other 로 보준한다.
func (fr FormatRules) Folder(t detect.Type, ext string) string {
	switch t {
	case detect.DRMONE, detect.FasooDRM:
		if f, ok := fr.DRMFolders[t.String()]; ok {
			return f
		}
		return fr.fallbackOther()
	case detect.Zip, detect.CFB, detect.PDF, detect.Gzip, detect.RTF, detect.HTML, detect.XML, detect.Image, detect.Unknown:
		if f, ok := fr.Folders[normalizeExt(ext)]; ok {
			return f
		}
		return fr.typeFallback(t)
	default:
		return fr.fallbackOther()
	}
}

// typeFallback 은 매핑에 없는 타입을 보험 폴더명으로 이끈다.
func (fr FormatRules) typeFallback(t detect.Type) string {
	switch t {
	case detect.Zip:
		return fr.fb("zip")
	case detect.CFB:
		return fr.fb("cfb")
	case detect.Image:
		return fr.fb("image")
	default:
		return fr.fallbackOther()
	}
}

// fb 는 fallback 맵에서 키를 찾되 없으면 other 를 돌려준다.
func (fr FormatRules) fb(key string) string {
	if f, ok := fr.Fallbacks[key]; ok {
		return f
	}
	return fr.fallbackOther()
}

func (fr FormatRules) fallbackOther() string {
	return fr.fb("other")
}

// normalizeExt 는 "XLS" -> ".xls" 처럼 확장자를 rules foldr 키 형식으로 정규화한다.
func normalizeExt(ext string) string {
	e := strings.ToLower(ext)
	if e == "" || e[0] != '.' {
		return "." + e
	}
	return e
}
