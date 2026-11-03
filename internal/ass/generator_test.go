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

func TestSynchronizeCaptionWords(t *testing.T) {
	words := []models.CaptionWord{
		{Text: "Mano", Start: 1.00, End: 1.30},
		{Text: "olha", Start: 1.31, End: 1.33}, // duração 0.02s -> deve ser podada!
		{Text: "isso", Start: 1.40, End: 1.80},
	}

	// 1. Deslocamento positivo
	syncedPos := SynchronizeCaptionWords(words, 0.200)
	if len(syncedPos) != 2 {
		t.Fatalf("esperava 2 palavras (uma podada), obtido %d", len(syncedPos))
	}
	if syncedPos[0].Text != "Mano" || syncedPos[0].Start != 1.200 || syncedPos[0].End != 1.500 {
		t.Fatalf("palavra 0 desalinhada: %+v", syncedPos[0])
	}

	// 2. Deslocamento negativo
	wordsNeg := []models.CaptionWord{
		{Text: "Comeco", Start: 0.10, End: 0.40},
	}
	syncedNeg := SynchronizeCaptionWords(wordsNeg, -0.50)
	if len(syncedNeg) != 1 {
		t.Fatalf("esperava 1 palavra, obtido %d", len(syncedNeg))
	}
	if syncedNeg[0].Start < 0.0 {
		t.Fatalf("início não pode ser negativo: %f", syncedNeg[0].Start)
	}

	// 3. Palavra totalmente podada no início
	wordsTrimmed := []models.CaptionWord{
		{Text: "Passado", Start: 0.01, End: 0.03},
	}
	syncedTrim := SynchronizeCaptionWords(wordsTrimmed, 0.0)
	if len(syncedTrim) != 0 {
		t.Fatalf("esperava palavra podada (<0.04s), obtido %d", len(syncedTrim))
	}
}


