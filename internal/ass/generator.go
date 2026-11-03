// Package ass gera arquivos de legenda vetorial SubStation Alpha (.ass v4.00+)
// em resolução 1080x1920 com karaokê palavra-por-palavra, pop-in elástico e conversão BGR.
package ass

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/pedro/go-niceclip-pkg/models"
)

var impactWordRegex = regexp.MustCompile(`(?i)(!|clutch|ace|penta|quadra|capa|headshot|insano|absurdo|mentira|imposs[ií]vel|caraca|clipa|ganhamos|morri|socorro|gg|bizarro|surreal)`)

func isImpactWord(w string) bool {
	return impactWordRegex.MatchString(w)
}

// HexToASSColor converte "#RRGGBB" para o formato BGR do SubStation Alpha "&H00BBGGRR".
func HexToASSColor(hexStr string, alphaByte int) string {
	clean := strings.TrimSpace(strings.TrimPrefix(hexStr, "#"))
	if len(clean) != 6 {
		clean = "FFFFFF"
	}
	r := clean[0:2]
	g := clean[2:4]
	b := clean[4:6]
	if alphaByte < 0 {
		alphaByte = 0
	}
	if alphaByte > 255 {
		alphaByte = 255
	}
	return fmt.Sprintf("&H%02X%s%s%s", alphaByte, strings.ToUpper(b), strings.ToUpper(g), strings.ToUpper(r))
}

// FormatASSTime formata segundos float64 no padrão SubStation Alpha "H:MM:SS.cc".
func FormatASSTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	totalCs := int(math.Round(sec * 100))
	cs := totalCs % 100
	totalSec := totalCs / 100
	s := totalSec % 60
	totalMin := totalSec / 60
	m := totalMin % 60
	h := totalMin / 60
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs)
}

// SynchronizeCaptionWords sincroniza as palavras com o deslocamento temporal (coldOpen + audioOffset),
// descartando palavras com duração <= 0.04s e limitando o início a >= 0.0s.
func SynchronizeCaptionWords(words []models.CaptionWord, timeOffsetSec float64) []models.CaptionWord {
	var synced []models.CaptionWord
	for _, w := range words {
		newStart := math.Round((w.Start+timeOffsetSec)*1000) / 1000
		newEnd := math.Round((w.End+timeOffsetSec)*1000) / 1000
		dur := math.Round((newEnd-newStart)*1000) / 1000
		// Descarta palavras com duração <= 0.04s
		if dur <= 0.04 {
			continue
		}
		if newStart < 0.0 {
			newStart = 0.0
			if newEnd <= newStart {
				newEnd = newStart + 0.10
			}
		}
		synced = append(synced, models.CaptionWord{
			Text:    w.Text,
			Start:   newStart,
			End:     newEnd,
			Speaker: w.Speaker,
		})
	}
	return synced
}

// GenerateKaraokeASS constrói o conteúdo completo do arquivo .ass para um clipe 1080x1920.
func GenerateKaraokeASS(words []models.CaptionWord, style models.CaptionStyleConfig, timeOffsetSec float64) string {
	syncedWords := SynchronizeCaptionWords(words, timeOffsetSec)
	if style.FontFamily == "" {
		style = models.DefaultCaptionStyle()
	}
	wordsPerBlock := style.WordsPerBlock
	if wordsPerBlock <= 0 {
		wordsPerBlock = 2
	}
	fontSize := style.FontSize
	if fontSize <= 0 {
		fontSize = 72
	}

	primaryASS := HexToASSColor(style.PrimaryColor, 0)
	highlightASS := HexToASSColor(style.HighlightColor, 0)
	strokeASS := HexToASSColor(style.StrokeColor, 0)
	boxAlpha := int(math.Round((1.0 - math.Max(0.1, math.Min(1.0, style.BoxOpacity))) * 255.0))
	backASS := HexToASSColor(style.BoxColor, boxAlpha)

	borderStyle := 1
	outline := style.StrokeWidth
	if outline < 0 {
		outline = 6
	}
	shadow := 4
	if style.BoxBackground {
		borderStyle = 3
		shadow = 0
	}

	posYPct := style.PositionY
	if posYPct <= 0 {
		posYPct = 72.0
	}
	posYPx := int(math.Round((posYPct / 100.0) * 1920.0))
	if posYPx < 120 {
		posYPx = 120
	}
	if posYPx > 1800 {
		posYPx = 1800
	}

	var sb strings.Builder
	sb.WriteString("[Script Info]\n")
	sb.WriteString("; Script gerado automaticamente pelo go-niceclip-render v4.0\n")
	sb.WriteString("ScriptType: v4.00+\n")
	sb.WriteString("PlayResX: 1080\n")
	sb.WriteString("PlayResY: 1920\n")
	sb.WriteString("WrapStyle: 0\n")
	sb.WriteString("ScaledBorderAndShadow: yes\n\n")

	sb.WriteString("[V4+ Styles]\n")
	sb.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	sb.WriteString(fmt.Sprintf(
		"Style: Karaoke,%s,%d,%s,%s,%s,%s,-1,0,0,0,100,100,1,0,%d,%d,%d,5,40,40,40,1\n\n",
		style.FontFamily, fontSize, primaryASS, highlightASS, strokeASS, backASS, borderStyle, outline, shadow,
	))

	sb.WriteString("[Events]\n")
	sb.WriteString("Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	for i := 0; i < len(syncedWords); i += wordsPerBlock {
		endIdx := i + wordsPerBlock
		if endIdx > len(syncedWords) {
			endIdx = len(syncedWords)
		}
		block := syncedWords[i:endIdx]
		if len(block) == 0 {
			continue
		}

		// Emite um evento por palavra ativa no bloco para destacar a palavra atual com highlightASS
		for activeIdx, activeWord := range block {
			wStart := activeWord.Start
			wEnd := activeWord.End
			if activeIdx+1 < len(block) {
				nextStart := block[activeIdx+1].Start
				if nextStart > wStart && nextStart < wEnd+0.25 {
					wEnd = nextStart
				}
			}
			if wEnd <= wStart {
				wEnd = wStart + 0.15
			}

			animTag := ""
			switch style.AnimationType {
			case "pop-in":
				animTag = `\fscx92\fscy92\t(0,90,\fscx106\fscy106)\t(90,180,\fscx100\fscy100)`
			case "bounce":
				animTag = `\fscx85\fscy85\t(0,110,\fscx110\fscy110)\t(110,210,\fscx100\fscy100)`
			case "fade":
				animTag = `\fad(60,40)`
			}

			var lineText strings.Builder
			lineText.WriteString(fmt.Sprintf(`{\an5\pos(540,%d)%s}`, posYPx, animTag))

			for j, w := range block {
				txt := strings.TrimSpace(w.Text)
				if style.AllCaps {
					txt = strings.ToUpper(txt)
				}
				txt = strings.ReplaceAll(txt, "{", "")
				txt = strings.ReplaceAll(txt, "}", "")
				if j > 0 {
					lineText.WriteString(" ")
				}
				if j == activeIdx {
					if isImpactWord(txt) {
						impactASS := HexToASSColor("#22D3EE", 0)
						lineText.WriteString(fmt.Sprintf(`{\1c%s\fscx124\fscy124}%s{\1c%s\fscx100\fscy100}`, impactASS, txt, primaryASS))
					} else {
						lineText.WriteString(fmt.Sprintf(`{\1c%s\fscx108\fscy108}%s{\1c%s\fscx100\fscy100}`, highlightASS, txt, primaryASS))
					}
				} else {
					lineText.WriteString(fmt.Sprintf(`{\1c%s}%s`, primaryASS, txt))
				}
			}

			sb.WriteString(fmt.Sprintf(
				"Dialogue: 0,%s,%s,Karaoke,,0,0,0,,%s\n",
				FormatASSTime(wStart),
				FormatASSTime(wEnd),
				lineText.String(),
			))
		}
	}

	return sb.String()
}

func WriteASSFile(targetPath string, words []models.CaptionWord, style models.CaptionStyleConfig, timeOffsetSec float64) error {
	content := GenerateKaraokeASS(words, style, timeOffsetSec)
	return os.WriteFile(targetPath, []byte(content), 0644)
}

