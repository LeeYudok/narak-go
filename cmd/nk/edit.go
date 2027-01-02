package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"narak"
)

type editSpec struct {
	Replace      map[string]string   `json:"replace"`
	Fields       map[string]string   `json:"fields"`
	LabelCells   []labelCellEditJSON `json:"label_cells"`
	Checkboxes   []checkboxEditJSON  `json:"checkboxes"`
	TableRows    []tableRowEditJSON  `json:"table_rows"`
	Images       []imageEditJSON     `json:"images"`
	PageControls *pageControlJSON    `json:"page_controls"`
}

type pageControlJSON struct {
	Header          *string `json:"header"`
	Footer          *string `json:"footer"`
	PageNum         *bool   `json:"page_num"`
	PageNumPos      string  `json:"page_num_pos"`
	PageNumFormat   string  `json:"page_num_format"`
	PageNumSideChar *string `json:"page_num_side_char"`
}

type labelCellEditJSON struct {
	Label      string `json:"label"`
	Value      string `json:"value"`
	Direction  string `json:"direction"`
	Occurrence int    `json:"occurrence"`
}

type checkboxEditJSON struct {
	Label   string `json:"label"`
	Checked bool   `json:"checked"`
}

type tableRowEditJSON struct {
	TableIndex  int        `json:"table_index"`
	MatchHeader string     `json:"match_header"`
	AppendRows  [][]string `json:"append_rows"`
	DeleteRows  []int      `json:"delete_rows"`
}

type imageEditJSON struct {
	Marker   string  `json:"marker"`
	Path     string  `json:"path"`
	WidthMM  float64 `json:"width_mm"`
	HeightMM float64 `json:"height_mm"`
}

func readEditPlan(path string) (narak.FormEditPlan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return narak.FormEditPlan{}, err
	}
	var spec editSpec
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return narak.FormEditPlan{}, fmt.Errorf("edit map: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return narak.FormEditPlan{}, fmt.Errorf("edit map: expected a single JSON object")
	}
	replacements := make([]narak.TextReplacement, 0, len(spec.Replace)+len(spec.Fields))
	for key, value := range spec.Replace {
		replacements = append(replacements, narak.TextReplacement{Find: key, With: value})
	}
	for key, value := range spec.Fields {
		if key == "" {
			return narak.FormEditPlan{}, fmt.Errorf("edit map: empty field name")
		}
		replacements = append(replacements, narak.TextReplacement{Find: "{{" + key + "}}", With: value})
	}
	sort.Slice(replacements, func(i, j int) bool { return replacements[i].Find < replacements[j].Find })

	plan := narak.FormEditPlan{Replacements: replacements}
	for _, lc := range spec.LabelCells {
		plan.LabelCells = append(plan.LabelCells, narak.LabelCellEdit{
			Label:      lc.Label,
			Value:      lc.Value,
			Direction:  lc.Direction,
			Occurrence: lc.Occurrence,
		})
	}
	for _, cb := range spec.Checkboxes {
		plan.Checkboxes = append(plan.Checkboxes, narak.CheckboxEdit{
			Label:   cb.Label,
			Checked: cb.Checked,
		})
	}
	for _, tr := range spec.TableRows {
		plan.TableRows = append(plan.TableRows, narak.TableRowEdit{
			TableIndex:  tr.TableIndex,
			MatchHeader: tr.MatchHeader,
			AppendRows:  tr.AppendRows,
			DeleteRows:  tr.DeleteRows,
		})
	}
	baseDir := filepath.Dir(path)
	for _, im := range spec.Images {
		if strings.TrimSpace(im.Path) == "" {
			return narak.FormEditPlan{}, fmt.Errorf("edit map: image path is required for marker %q", im.Marker)
		}
		imgPath := im.Path
		if !filepath.IsAbs(imgPath) {
			imgPath = filepath.Join(baseDir, imgPath)
		}
		imgBytes, err := os.ReadFile(imgPath)
		if err != nil {
			return narak.FormEditPlan{}, fmt.Errorf("edit map: read image %s: %w", imgPath, err)
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(imgPath)), ".")
		plan.Images = append(plan.Images, narak.ImageInsertEdit{
			Marker:   im.Marker,
			Format:   ext,
			Data:     imgBytes,
			WidthMM:  im.WidthMM,
			HeightMM: im.HeightMM,
		})
	}
	if spec.PageControls != nil {
		plan.PageControls = &narak.PageControlEdit{
			Header:          spec.PageControls.Header,
			Footer:          spec.PageControls.Footer,
			PageNum:         spec.PageControls.PageNum,
			PageNumPos:      spec.PageControls.PageNumPos,
			PageNumFormat:   spec.PageControls.PageNumFormat,
			PageNumSideChar: spec.PageControls.PageNumSideChar,
		}
	}
	return plan, nil
}

func runEdit(args []string) error {
	flags := flag.NewFlagSet("edit", flag.ContinueOnError)
	mapPath := flags.String("map", "", "JSON object with replace and fields maps")
	output := flags.String("o", "", "edited output document")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 || *mapPath == "" || *output == "" {
		return fmt.Errorf("usage: nk edit -map edits.json -o output.hwp[x] input.hwp[x]")
	}
	input := flags.Arg(0)
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	format, err := narak.ValidateHWP(data)
	if err != nil {
		return err
	}
	if (format != "hwp" && format != "hwpx") || !strings.EqualFold(filepath.Ext(*output), "."+format) {
		return fmt.Errorf("edit: output format must match the input HWP 5.x or HWPX format")
	}
	if err := requireSeparateOutput(input, *output); err != nil {
		return err
	}
	plan, err := readEditPlan(*mapPath)
	if err != nil {
		return err
	}
	result, summary, err := narak.ApplyFormEdits(data, plan)
	if err != nil {
		return err
	}
	if _, err := narak.ValidateHWP(result); err != nil {
		return fmt.Errorf("edit: invalid output: %w", err)
	}
	if err := writeEditedFile(*output, result); err != nil {
		return err
	}
	total := summary.Replacements + summary.LabelCells + summary.Checkboxes + summary.RowsAppended + summary.RowsDeleted + summary.ImagesInserted + summary.PageControlsUpdated
	fmt.Printf("edited %d match(es) -> %s\n", total, *output)
	return nil
}

func requireSeparateOutput(input, output string) error {
	source, err := os.Stat(input)
	if err != nil {
		return err
	}
	destination, err := os.Stat(output)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if os.SameFile(source, destination) {
		return fmt.Errorf("edit: output must be a different file")
	}
	return nil
}

func writeEditedFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nk-edit-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type validateJSONFile struct {
	Path       string               `json:"path"`
	Structure  validateJSONStruct   `json:"structure"`
	PageReview validateJSONPageView `json:"page_review"`
}

type validateJSONStruct struct {
	OK             bool                `json:"ok"`
	Format         string              `json:"format"`
	Message        string              `json:"message,omitempty"`
	Sections       int                 `json:"sections"`
	Paragraphs     int                 `json:"paragraphs"`
	Tables         int                 `json:"tables"`
	EstimatedPages int                 `json:"estimated_pages"`
	LayoutIssues   []narak.LayoutIssue `json:"layout_issues,omitempty"`
	Error          string              `json:"error,omitempty"`
}

type validateJSONPageView struct {
	Status       string `json:"status"`
	HancomCompat string `json:"hancom_compat"`
	Note         string `json:"note"`
}

type validateJSONReport struct {
	Files []validateJSONFile `json:"files"`
}

func runValidate(args []string) error {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print validation report as JSON separating structure and page review")
	strict := flags.Bool("strict", false, "fail if layout lint finds any error-severity issue")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() == 0 {
		return fmt.Errorf("usage: nk validate [-json] [-strict] <file.hwp|file.hwpx>...")
	}
	var failures []error
	var reportJSON validateJSONReport
	for _, path := range flags.Args() {
		data, err := os.ReadFile(path)
		if err != nil {
			failures = append(failures, err)
			if *asJSON {
				reportJSON.Files = append(reportJSON.Files, validateJSONFile{
					Path: path,
					Structure: validateJSONStruct{
						OK:    false,
						Error: err.Error(),
					},
					PageReview: validateJSONPageView{
						Status:       "not_verified",
						HancomCompat: "not_verified",
						Note:         "structure check only; verify page layout and rendering separately",
					},
				})
			}
			continue
		}
		rep, err := narak.InspectHWP(data)
		if err != nil {
			failures = append(failures, fmt.Errorf("validate %s: %w", path, err))
			if *asJSON {
				reportJSON.Files = append(reportJSON.Files, validateJSONFile{
					Path: path,
					Structure: validateJSONStruct{
						OK:     false,
						Format: rep.Format,
						Error:  err.Error(),
					},
					PageReview: validateJSONPageView{
						Status:       rep.PageReview,
						HancomCompat: rep.HancomCompat,
						Note:         "structure check only; verify page layout and rendering separately",
					},
				})
			}
			continue
		}
		layoutErrors := 0
		for _, iss := range rep.LayoutIssues {
			if iss.Severity == "error" {
				layoutErrors++
			}
		}
		if *strict && layoutErrors > 0 {
			failures = append(failures, fmt.Errorf("validate %s: %d layout error(s)", path, layoutErrors))
		}
		if *asJSON {
			reportJSON.Files = append(reportJSON.Files, validateJSONFile{
				Path: path,
				Structure: validateJSONStruct{
					OK:             rep.StructureOK && (!*strict || layoutErrors == 0),
					Format:         rep.Format,
					Message:        rep.StructureMsg,
					Sections:       rep.Sections,
					Paragraphs:     rep.Paragraphs,
					Tables:         rep.Tables,
					EstimatedPages: rep.EstimatedPages,
					LayoutIssues:   rep.LayoutIssues,
				},
				PageReview: validateJSONPageView{
					Status:       rep.PageReview,
					HancomCompat: rep.HancomCompat,
					Note:         "structure check only; verify page layout and rendering separately",
				},
			})
			continue
		}
		fmt.Printf("OK\t%s\tstructure=ok\tsections=%d\tparagraphs=%d\ttables=%d\tpage_review=%s\thancom_compat=%s\t%s\n",
			rep.Format, rep.Sections, rep.Paragraphs, rep.Tables, rep.PageReview, rep.HancomCompat, path)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(reportJSON); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}
