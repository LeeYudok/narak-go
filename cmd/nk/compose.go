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
	"strings"

	"narak"
)

type composeSpecJSON struct {
	Preset      string               `json:"preset"`
	Title       string               `json:"title"`
	Subtitle    string               `json:"subtitle"`
	Org         string               `json:"org"`
	Author      string               `json:"author"`
	Date        string               `json:"date"`
	DocNumber   string               `json:"doc_number"`
	Page        *pageSpecJSON        `json:"page"`
	Header      string               `json:"header"`
	Footer      string               `json:"footer"`
	ShowPageNum *bool                `json:"show_page_num"`
	Official    *officialMetaJSON    `json:"official"`
	Press       *pressMetaJSON       `json:"press"`
	Minutes     *minutesMetaJSON     `json:"minutes"`
	Briefing    *briefingMetaJSON    `json:"briefing"`
	Notice      *noticeMetaJSON      `json:"notice"`
	Cover       *coverSpecJSON       `json:"cover"`
	Summary     string               `json:"summary"`
	Sections    []composeSectionJSON `json:"sections"`
}

type pageSpecJSON struct {
	WidthMM      float64 `json:"width_mm"`
	HeightMM     float64 `json:"height_mm"`
	MarginLeft   float64 `json:"margin_left_mm"`
	MarginRight  float64 `json:"margin_right_mm"`
	MarginTop    float64 `json:"margin_top_mm"`
	MarginBottom float64 `json:"margin_bottom_mm"`
	HeaderMargin float64 `json:"header_margin_mm"`
	FooterMargin float64 `json:"footer_margin_mm"`
	Landscape    bool    `json:"landscape"`
}

type officialMetaJSON struct {
	Recipient   string   `json:"recipient"`
	Via         string   `json:"via"`
	Subject     string   `json:"subject"`
	Sender      string   `json:"sender"`
	Attachments []string `json:"attachments"`
	Enforcement string   `json:"enforcement"`
	Contact     string   `json:"contact"`
	Disclosure  string   `json:"disclosure"`
	ShowEndMark bool     `json:"show_end_mark"`
}

type coverSpecJSON struct {
	Enabled  bool           `json:"enabled"`
	Category string         `json:"category"`
	Title    string         `json:"title"`
	Subtitle string         `json:"subtitle"`
	Org      string         `json:"org"`
	Date     string         `json:"date"`
	Author   string         `json:"author"`
	Meta     []keyValueJSON `json:"meta"`
}

type keyValueJSON struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type composeSectionJSON struct {
	Heading   string             `json:"heading"`
	Level     int                `json:"level"`
	PageBreak bool               `json:"page_break"`
	Blocks    []composeBlockJSON `json:"blocks"`
}

type pressMetaJSON struct {
	Embargo     string   `json:"embargo"`
	ReleaseDate string   `json:"release_date"`
	Department  string   `json:"department"`
	Contact     string   `json:"contact"`
	Attachments []string `json:"attachments"`
}

type minutesMetaJSON struct {
	DateTime   string   `json:"date_time"`
	Location   string   `json:"location"`
	Department string   `json:"department"`
	Attendees  string   `json:"attendees"`
	Recorder   string   `json:"recorder"`
	Approvers  []string `json:"approvers"`
}

type briefingMetaJSON struct {
	Department string   `json:"department"`
	Contact    string   `json:"contact"`
	Highlights []string `json:"highlights"`
}

type noticeMetaJSON struct {
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Schedule string `json:"schedule"`
	Location string `json:"location"`
	Contact  string `json:"contact"`
	Issuer   string `json:"issuer"`
}

type composeImageJSON struct {
	Path     string  `json:"path"`
	WidthMM  float64 `json:"width_mm"`
	HeightMM float64 `json:"height_mm"`
	Caption  string  `json:"caption"`
}

type composeBlockJSON struct {
	Kind  string            `json:"kind"`
	Text  string            `json:"text"`
	Items []string          `json:"items"`
	Level int               `json:"level"`
	Align string            `json:"align"`
	Lang  string            `json:"lang"`
	Title string            `json:"title"`
	Table *composeTableJSON `json:"table"`
	Image *composeImageJSON `json:"image"`
}

type composeTableJSON struct {
	Caption      string            `json:"caption"`
	Headers      []string          `json:"headers"`
	Rows         [][]string        `json:"rows"`
	Cells        []composeCellJSON `json:"cells"`
	ColWeights   []int             `json:"col_weights"`
	Aligns       []string          `json:"aligns"`
	HeaderBg     string            `json:"header_bg"`
	RepeatHeader *bool             `json:"repeat_header"`
}

type composeCellJSON struct {
	Row       int    `json:"row"`
	Col       int    `json:"col"`
	RowSpan   int    `json:"row_span"`
	ColSpan   int    `json:"col_span"`
	Text      string `json:"text"`
	Align     string `json:"align"`
	VertAlign string `json:"vert_align"`
	BgColor   string `json:"bg_color"`
	Bold      bool   `json:"bold"`
}

func readComposeSpec(path string) (narak.ComposeSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return narak.ComposeSpec{}, err
	}
	var dto composeSpecJSON
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&dto); err != nil {
		return narak.ComposeSpec{}, fmt.Errorf("compose spec: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return narak.ComposeSpec{}, fmt.Errorf("compose spec: expected a single JSON object")
	}
	return dto.toSpec(filepath.Dir(path))
}

func (d composeSpecJSON) toSpec(baseDir string) (narak.ComposeSpec, error) {
	spec := narak.ComposeSpec{
		Preset:      narak.DocPreset(strings.ToLower(strings.TrimSpace(d.Preset))),
		Title:       d.Title,
		Subtitle:    d.Subtitle,
		Org:         d.Org,
		Author:      d.Author,
		Date:        d.Date,
		DocNumber:   d.DocNumber,
		Header:      d.Header,
		Footer:      d.Footer,
		ShowPageNum: d.ShowPageNum,
		Summary:     d.Summary,
	}
	if d.Page != nil {
		spec.Page = &narak.PageSpec{
			WidthMM:      d.Page.WidthMM,
			HeightMM:     d.Page.HeightMM,
			MarginLeft:   d.Page.MarginLeft,
			MarginRight:  d.Page.MarginRight,
			MarginTop:    d.Page.MarginTop,
			MarginBottom: d.Page.MarginBottom,
			HeaderMargin: d.Page.HeaderMargin,
			FooterMargin: d.Page.FooterMargin,
			Landscape:    d.Page.Landscape,
		}
	}
	if d.Official != nil {
		spec.Official = &narak.OfficialMeta{
			Recipient:   d.Official.Recipient,
			Via:         d.Official.Via,
			Subject:     d.Official.Subject,
			Sender:      d.Official.Sender,
			Attachments: d.Official.Attachments,
			Enforcement: d.Official.Enforcement,
			Contact:     d.Official.Contact,
			Disclosure:  d.Official.Disclosure,
			ShowEndMark: d.Official.ShowEndMark,
		}
	}
	if d.Press != nil {
		spec.Press = &narak.PressMeta{
			Embargo:     d.Press.Embargo,
			ReleaseDate: d.Press.ReleaseDate,
			Department:  d.Press.Department,
			Contact:     d.Press.Contact,
			Attachments: d.Press.Attachments,
		}
	}
	if d.Minutes != nil {
		spec.Minutes = &narak.MinutesMeta{
			DateTime:   d.Minutes.DateTime,
			Location:   d.Minutes.Location,
			Department: d.Minutes.Department,
			Attendees:  d.Minutes.Attendees,
			Recorder:   d.Minutes.Recorder,
			Approvers:  d.Minutes.Approvers,
		}
	}
	if d.Briefing != nil {
		spec.Briefing = &narak.BriefingMeta{
			Department: d.Briefing.Department,
			Contact:    d.Briefing.Contact,
			Highlights: d.Briefing.Highlights,
		}
	}
	if d.Notice != nil {
		spec.Notice = &narak.NoticeMeta{
			Kind:     d.Notice.Kind,
			Target:   d.Notice.Target,
			Schedule: d.Notice.Schedule,
			Location: d.Notice.Location,
			Contact:  d.Notice.Contact,
			Issuer:   d.Notice.Issuer,
		}
	}
	if d.Cover != nil {
		meta := make([]narak.KeyValue, 0, len(d.Cover.Meta))
		for _, kv := range d.Cover.Meta {
			meta = append(meta, narak.KeyValue{Key: kv.Key, Value: kv.Value})
		}
		spec.Cover = &narak.CoverSpec{
			Enabled:  d.Cover.Enabled,
			Category: d.Cover.Category,
			Title:    d.Cover.Title,
			Subtitle: d.Cover.Subtitle,
			Org:      d.Cover.Org,
			Date:     d.Cover.Date,
			Author:   d.Cover.Author,
			Meta:     meta,
		}
	}
	spec.Sections = make([]narak.ComposeSection, 0, len(d.Sections))
	for _, s := range d.Sections {
		blocks := make([]narak.ComposeBlock, 0, len(s.Blocks))
		for _, b := range s.Blocks {
			cb := narak.ComposeBlock{
				Kind:  b.Kind,
				Text:  b.Text,
				Items: b.Items,
				Level: b.Level,
				Align: b.Align,
				Lang:  b.Lang,
				Title: b.Title,
			}
			if b.Table != nil {
				cells := make([]narak.ComposeCell, 0, len(b.Table.Cells))
				for _, c := range b.Table.Cells {
					cells = append(cells, narak.ComposeCell{
						Row:       c.Row,
						Col:       c.Col,
						RowSpan:   c.RowSpan,
						ColSpan:   c.ColSpan,
						Text:      c.Text,
						Align:     c.Align,
						VertAlign: c.VertAlign,
						BgColor:   c.BgColor,
						Bold:      c.Bold,
					})
				}
				cb.Table = &narak.ComposeTable{
					Caption:      b.Table.Caption,
					Headers:      b.Table.Headers,
					Rows:         b.Table.Rows,
					Cells:        cells,
					ColWeights:   b.Table.ColWeights,
					Aligns:       b.Table.Aligns,
					HeaderBg:     b.Table.HeaderBg,
					RepeatHeader: b.Table.RepeatHeader,
				}
			}
			if b.Image != nil {
				if strings.TrimSpace(b.Image.Path) == "" {
					return narak.ComposeSpec{}, fmt.Errorf("compose spec: image path is required")
				}
				imgPath := b.Image.Path
				if !filepath.IsAbs(imgPath) {
					imgPath = filepath.Join(baseDir, imgPath)
				}
				imgBytes, err := os.ReadFile(imgPath)
				if err != nil {
					return narak.ComposeSpec{}, fmt.Errorf("compose spec: read image %s: %w", imgPath, err)
				}
				ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(imgPath)), ".")
				cb.Image = &narak.ComposeImage{
					Format:   ext,
					Data:     imgBytes,
					WidthMM:  b.Image.WidthMM,
					HeightMM: b.Image.HeightMM,
					Caption:  b.Image.Caption,
				}
			}
			blocks = append(blocks, cb)
		}
		spec.Sections = append(spec.Sections, narak.ComposeSection{
			Heading:   s.Heading,
			Level:     s.Level,
			PageBreak: s.PageBreak,
			Blocks:    blocks,
		})
	}
	return spec, nil
}

func runCompose(args []string) error {
	flags := flag.NewFlagSet("compose", flag.ContinueOnError)
	specPath := flags.String("spec", "", "JSON document composition spec")
	output := flags.String("o", "", "output document path (.hwpx or .hwp)")
	previewDir := flags.String("preview", "", "optional directory to write offline SVG page previews")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *specPath == "" || *output == "" {
		return fmt.Errorf("usage: nk compose -spec spec.json -o output.hwpx|output.hwp [-preview dir]")
	}
	ext := strings.ToLower(filepath.Ext(*output))
	if ext != ".hwpx" && ext != ".hwp" {
		return fmt.Errorf("compose: output must be .hwpx or .hwp, got %s", *output)
	}
	spec, err := readComposeSpec(*specPath)
	if err != nil {
		return err
	}
	doc, err := narak.Compose(spec)
	if err != nil {
		return err
	}
	codec, err := narak.CodecFor(*output)
	if err != nil {
		return err
	}
	data, err := codec.Encode(doc)
	if err != nil {
		return err
	}
	report, err := narak.InspectHWP(data)
	if err != nil {
		return fmt.Errorf("compose: invalid output: %w", err)
	}
	if err := writeEditedFile(*output, data); err != nil {
		return err
	}
	if *previewDir != "" {
		if _, _, err := narak.WritePreview(*previewDir, *output); err != nil {
			return fmt.Errorf("compose preview: %w", err)
		}
	}
	fmt.Printf("composed %s -> %s (structure=ok sections=%d paragraphs=%d tables=%d page_review=%s hancom_compat=%s)\n",
		spec.Preset, *output, report.Sections, report.Paragraphs, report.Tables, report.PageReview, report.HancomCompat)
	return nil
}
