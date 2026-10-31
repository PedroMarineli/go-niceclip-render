package ass

import (
	"strings"
	"testing"

	"github.com/pedro/go-niceclip-pkg/models"
)

func TestHexToASSColor(t *testing.T) {
	got := HexToASSColor("#FFE600", 0)
	if got != "&H0000E6FF" {
		t.Fatalf("esperado &H0000E6FF, obtido %s", got)
	}
}

func TestGenerateKaraokeASS(t *testing.T) {
	words := []models.CaptionWord{
		{Text: "Que", Start: 0.0, End: 0.4},
		{Text: "clutch", Start: 0.4, End: 1.0},
		{Text: "insano!", Start: 1.0, End: 1.8},
	}
	style := models.DefaultCaptionStyle()
	out := GenerateKaraokeASS(words, style, 0)
	if !strings.Contains(out, "PlayResX: 1080") || !strings.Contains(out, "PlayResY: 1920") {
		t.Fatalf("cabeçalho de resolução 1080x1920 ausente")
	}
	if !strings.Contains(out, "CLUTCH") {
		t.Fatalf("esperava palavra em ALL CAPS no .ass")
	}
}

