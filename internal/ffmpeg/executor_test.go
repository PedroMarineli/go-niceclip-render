package ffmpeg

import (
	"strings"
	"testing"
)

func TestBuildAudioFilterChain(t *testing.T) {
	// 1. Deslocamento positivo -> adelay com :all=1
	filtersPos := BuildAudioFilterChain(0.250, false)
	if len(filtersPos) != 1 {
		t.Fatalf("esperava 1 filtro, obtido %d", len(filtersPos))
	}
	if filtersPos[0] != "adelay=250:all=1" {
		t.Fatalf("filtro inesperado para offset positivo: %s", filtersPos[0])
	}

	// 2. Deslocamento negativo -> atrim com apad
	filtersNeg := BuildAudioFilterChain(-0.150, false)
	if len(filtersNeg) != 1 {
		t.Fatalf("esperava 1 filtro, obtido %d", len(filtersNeg))
	}
	if filtersNeg[0] != "atrim=start=0.150,asetpts=PTS-STARTPTS,apad" {
		t.Fatalf("filtro inesperado para offset negativo: %s", filtersNeg[0])
	}

	// 3. Deslocamento zero sem normalização -> nenhum filtro
	filtersZero := BuildAudioFilterChain(0.000, false)
	if len(filtersZero) != 0 {
		t.Fatalf("esperava 0 filtros para offset zero, obtido %d", len(filtersZero))
	}

	// 4. Deslocamento positivo com normalização loudnorm
	filtersNorm := BuildAudioFilterChain(0.300, true)
	if len(filtersNorm) != 2 {
		t.Fatalf("esperava 2 filtros, obtido %d", len(filtersNorm))
	}
	if filtersNorm[0] != "adelay=300:all=1" {
		t.Fatalf("primeiro filtro deve ser adelay: %s", filtersNorm[0])
	}
	if !strings.HasPrefix(filtersNorm[1], "loudnorm=") {
		t.Fatalf("segundo filtro deve ser loudnorm: %s", filtersNorm[1])
	}
}

func TestDetectBestEncoder(t *testing.T) {
	// Preferência explícita libx264
	enc := DetectBestEncoder("libx264")
	if enc != "libx264" {
		t.Fatalf("esperava libx264, obtido %s", enc)
	}

	// Preferência auto ou vazia em ambiente sem nvidia-smi
	encAuto := DetectBestEncoder("auto")
	if encAuto != "libx264" && encAuto != "h264_nvenc" {
		t.Fatalf("encoder retornado inválido: %s", encAuto)
	}
}

func TestBuildFFmpegArgs(t *testing.T) {
	aFilters := BuildAudioFilterChain(0.200, true)
	args := BuildFFmpegArgs(5.0, 30.0, "/tmp/in.mp4", "[0:v]scale=1080:1920[v_out]", "[v_out]", "libx264", aFilters, "/tmp/out.mp4")

	argsStr := strings.Join(args, " ")
	if !strings.Contains(argsStr, "-c:v libx264") {
		t.Fatalf("esperava flag -c:v libx264 nos argumentos: %s", argsStr)
	}
	if !strings.Contains(argsStr, "adelay=200:all=1") {
		t.Fatalf("esperava filtro adelay nos argumentos: %s", argsStr)
	}
	if !strings.Contains(argsStr, "-pix_fmt yuv420p") {
		t.Fatalf("esperava -pix_fmt yuv420p nos argumentos: %s", argsStr)
	}
}
