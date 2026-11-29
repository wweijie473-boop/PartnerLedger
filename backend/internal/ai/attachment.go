package ai

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const imageExtractionPrompt = `请准确提取这张图片中的全部软件采购需求、模块清单、表格内容、席位数量、产品参数或业务文字说明。
保持原有条目与关键数字准确，用清晰简洁的中文纯文本整理输出。
用 JSON 对象返回：{"text": "提取出的完整结构化文本"}。如果图片完全空白或无法辨认任何文字，返回 {"text": ""}。`

func (d *DeepSeek) ExtractImageText(ctx context.Context, mimeType, imageBase64 string) (string, error) {
	if d.apiKey == "" || len(d.audioModels) == 0 {
		return "", ErrUnavailable
	}
	dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, imageBase64)
	userContent := []any{
		map[string]any{
			"type": "image_url",
			"image_url": map[string]string{
				"url": dataURI,
			},
		},
		map[string]string{
			"type": "text",
			"text": imageExtractionPrompt,
		},
	}
	candidates := d.orderedAudioCandidates()
	sawUnavailable := false
	for index, model := range candidates {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
		}
		raw, outcome, err := d.invokePayload(ctx, model, []any{
			map[string]any{"role": "user", "content": userContent},
		}, 1400, true)
		if outcome == outcomeAuthFatal {
			return "", err
		}
		if outcome == outcomeSuccess {
			var parsed struct {
				Text *string `json:"text"`
			}
			if json.Unmarshal(raw, &parsed) == nil && parsed.Text != nil {
				text := truncateRunes(strings.TrimSpace(*parsed.Text), 3200)
				d.clearAudioCooldown(model)
				return text, nil
			}
			outcome = outcomeInvalidOutput
			err = ErrResponse
		}
		switch outcome {
		case outcomeQuotaOrModelMissing:
			sawUnavailable = true
			d.markAudioCooldown(model, quotaCooldown)
		case outcomeTransientUnavailable:
			sawUnavailable = true
			d.markAudioCooldown(model, transientCooldown)
		case outcomeInvalidOutput:
			d.markAudioCooldown(model, transientCooldown)
		}
		if index+1 < len(candidates) {
			log.Printf("ai vision failover: %s failed (%v), switching to %s", model, err, candidates[index+1])
		}
	}
	if sawUnavailable {
		return "", ErrUnavailable
	}
	return "", ErrResponse
}

func ExtractDocumentBytes(filename string, raw []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".docx":
		return extractDocxText(raw)
	case ".xlsx":
		return extractXlsxText(raw)
	case ".txt", ".md", ".csv", ".tsv", ".json":
		if !utf8.Valid(raw) {
			return "", fmt.Errorf("unsupported text encoding")
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		return truncateRunes(strings.TrimSpace(text), 3200), nil
	default:
		return "", fmt.Errorf("unsupported document extension: %s", ext)
	}
}

func extractDocxText(raw []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		content, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		if err != nil {
			return "", err
		}
		dec := xml.NewDecoder(bytes.NewReader(content))
		var out strings.Builder
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "tab" {
					out.WriteString("\t")
				} else if t.Name.Local == "br" {
					out.WriteString("\n")
				}
			case xml.EndElement:
				if t.Name.Local == "p" || t.Name.Local == "tr" {
					out.WriteString("\n")
				} else if t.Name.Local == "tc" {
					out.WriteString(" | ")
				}
			case xml.CharData:
				out.Write(t)
			}
		}
		return truncateRunes(compactLines(out.String()), 3200), nil
	}
	return "", fmt.Errorf("word/document.xml not found")
}

func extractXlsxText(raw []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	var shared []string
	var sheets []*zip.File
	for _, f := range zr.File {
		if f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err == nil {
				data, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
				rc.Close()
				shared = parseSharedStrings(data)
			}
		} else if strings.HasPrefix(f.Name, "xl/worksheets/sheet") && strings.HasSuffix(f.Name, ".xml") {
			sheets = append(sheets, f)
		}
	}
	sort.Slice(sheets, func(i, j int) bool { return sheets[i].Name < sheets[j].Name })
	var out strings.Builder
	for idx, sf := range sheets {
		if idx >= 5 {
			break
		}
		rc, err := sf.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		rows := parseWorksheetRows(data, shared)
		for _, r := range rows {
			out.WriteString(strings.Join(r, " | "))
			out.WriteString("\n")
		}
	}
	return truncateRunes(compactLines(out.String()), 3200), nil
}

func parseSharedStrings(data []byte) []string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var res []string
	var cur strings.Builder
	inSI := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "si" {
				inSI = true
				cur.Reset()
			}
		case xml.EndElement:
			if t.Name.Local == "si" && inSI {
				res = append(res, strings.TrimSpace(cur.String()))
				inSI = false
			}
		case xml.CharData:
			if inSI {
				cur.Write(t)
			}
		}
	}
	return res
}

func parseWorksheetRows(data []byte, shared []string) [][]string {
	type xmlCell struct {
		Type   string `xml:"t,attr"`
		Value  string `xml:"v"`
		Inline struct {
			Text string `xml:"t"`
		} `xml:"is"`
	}
	type xmlRow struct {
		Cells []xmlCell `xml:"c"`
	}
	var ws struct {
		Rows []xmlRow `xml:"sheetData>row"`
	}
	if xml.Unmarshal(data, &ws) != nil {
		return nil
	}
	var out [][]string
	for _, r := range ws.Rows {
		if len(out) >= 120 {
			break
		}
		var cells []string
		nonEmpty := false
		for _, c := range r.Cells {
			val := strings.TrimSpace(c.Value)
			if c.Type == "s" {
				if idx, err := strconv.Atoi(val); err == nil && idx >= 0 && idx < len(shared) {
					val = shared[idx]
				}
			} else if c.Type == "inlineStr" {
				val = strings.TrimSpace(c.Inline.Text)
			}
			if val != "" {
				nonEmpty = true
			}
			cells = append(cells, val)
		}
		if nonEmpty {
			out = append(out, cells)
		}
	}
	return out
}

func compactLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n")
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}
