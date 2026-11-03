// Package ffmpeg constrói e executa o grafo filter_complex 9:16 (1080x1920) do FFmpeg
// com aceleração GPU (NVENC/AMF/QSV) ou CPU (libx264), Cold Open, Facecam Split, Blur BG,
// Efeitos Visuais, Mixagem de SFX, Loudnorm EBU R128 e telemetria real via -progress pipe:1.
package ffmpeg

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pedro/go-niceclip-pkg/media"
	"github.com/pedro/go-niceclip-pkg/models"
	"github.com/pedro/go-niceclip-render/internal/ass"
)

type RenderInput struct {
	RenderID      string
	ClipID        string
	JobID         string
	DataDir       string
	SrcVideoPath  string
	ClipData      models.ClipData
	RenderRequest models.RenderRequest
}

type RenderOutput struct {
	ExportFilename string
	ExportURL      string
	FullPath       string
	DurationSec    float64
	EncoderUsed    string
}

func DetectBestEncoder(preferred string) string {
	preferred = strings.ToLower(strings.TrimSpace(preferred))
	if preferred == "libx264" {
		return "libx264"
	}
	out, err := exec.Command("ffmpeg", "-encoders").CombinedOutput()
	if err != nil {
		return "libx264"
	}
	text := string(out)
	hasNvenc := strings.Contains(text, "h264_nvenc")
	hasGpu := exec.Command("nvidia-smi").Run() == nil
	if (preferred == "h264_nvenc" || preferred == "auto" || preferred == "") && hasNvenc && hasGpu {
		return "h264_nvenc"
	}
	return "libx264"
}

// BuildAudioFilterChain constrói a cadeia de filtros de áudio com adelay (positivo),
// atrim com apad (negativo) e normalização EBU R128 opcional.
func BuildAudioFilterChain(audioOffset float64, audioNorm bool) []string {
	var aFilters []string
	if audioOffset > 0.005 {
		delayMs := int(math.Round(audioOffset * 1000))
		aFilters = append(aFilters, fmt.Sprintf("adelay=%d:all=1", delayMs))
	} else if audioOffset < -0.005 {
		trimSec := math.Abs(audioOffset)
		aFilters = append(aFilters, fmt.Sprintf("atrim=start=%.3f,asetpts=PTS-STARTPTS,apad", trimSec))
	}
	if audioNorm {
		aFilters = append(aFilters, "loudnorm=I=-14:TP=-1.5:LRA=11")
	}
	return aFilters
}

// BuildFFmpegArgs constrói os argumentos completos de linha de comando para o FFmpeg.
func BuildFFmpegArgs(startSec, durationSec float64, srcPath, filterComplex, currentV, encoder string, aFilters []string, outVideoPath string) []string {
	args := []string{
		"-y",
		"-ss", fmt.Sprintf("%.3f", startSec),
		"-t", fmt.Sprintf("%.3f", durationSec),
		"-i", srcPath,
		"-filter_complex", filterComplex,
		"-map", currentV,
		"-map", "0:a?",
	}

	if encoder == "h264_nvenc" {
		args = append(args, "-c:v", "h264_nvenc", "-preset", "p4", "-cq", "21")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-crf", "22")
	}

	if len(aFilters) > 0 {
		args = append(args, "-af", strings.Join(aFilters, ","))
	}

	args = append(args,
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "192k",
		"-movflags", "+faststart",
		"-progress", "pipe:1",
		"-nostats",
		outVideoPath,
	)
	return args
}


// EscapeFFmpegFilterPath escapa barras e dois-pontos para o filtro subtitles/ass do FFmpeg.
func EscapeFFmpegFilterPath(p string) string {
	slash := filepath.ToSlash(p)
	slash = strings.ReplaceAll(slash, `\`, `/`)
	slash = strings.ReplaceAll(slash, `:`, `\:`)
	slash = strings.ReplaceAll(slash, `'`, `\'`)
	return slash
}

func ExecuteRender(in RenderInput, onProgress func(pct float64, msg string)) (*RenderOutput, error) {
	exportsDir := filepath.Join(in.DataDir, "exports")
	_ = os.MkdirAll(exportsDir, 0755)

	// 1. Resolve o arquivo de vídeo fonte
	srcPath := in.SrcVideoPath
	if srcPath == "" || !fileExists(srcPath) {
		if base := media.CleanBaseName(in.SrcVideoPath); base != "" {
			srcPath = media.FindMediaFile(base, in.DataDir, nil)
		}
	}
	if srcPath == "" || !fileExists(srcPath) {
		rawBase := media.CleanBaseName(in.ClipData.RawVideoURL)
		srcPath = media.FindMediaFile(rawBase, in.DataDir, nil)
	}
	if srcPath == "" || !fileExists(srcPath) {
		return nil, fmt.Errorf("arquivo de vídeo fonte não encontrado para o corte %s", in.ClipID)
	}

	// 2. Calcula janela de tempo (StartSec .. EndSec) limitada à duração real do vídeo fonte
	startSec := in.ClipData.StartSec
	endSec := in.ClipData.EndSec
	if in.RenderRequest.StartSec != nil {
		startSec = *in.RenderRequest.StartSec
	}
	if in.RenderRequest.EndSec != nil {
		endSec = *in.RenderRequest.EndSec
	}
	if startSec < 0 {
		startSec = 0
	}
	if endSec <= startSec {
		endSec = startSec + math.Max(5.0, in.ClipData.DurationSec)
	}

	if realDur := media.GetMediaDuration(srcPath); realDur != nil && *realDur > 0 {
		if startSec >= *realDur {
			clipLen := endSec - startSec
			startSec = 0
			endSec = math.Min(*realDur, clipLen)
		} else if endSec > *realDur {
			endSec = *realDur
		}
	}
	durationSec := math.Max(1.0, math.Round((endSec-startSec)*100)/100)

	// 3. Mescla legendas e estilo
	captions := in.ClipData.Captions
	if len(in.RenderRequest.Captions) > 0 {
		captions = in.RenderRequest.Captions
	}
	style := models.DefaultCaptionStyle()
	if in.RenderRequest.CaptionStyle != nil {
		style = *in.RenderRequest.CaptionStyle
	}
	effects := in.ClipData.Effects
	if len(in.RenderRequest.Effects) > 0 {
		effects = in.RenderRequest.Effects
	}

	// 4. Verifica se há Cold Open Teaser
	var coldOpenOffset float64 = 0
	for _, eff := range effects {
		if eff.Type == "cold-open" && eff.EndSec > eff.StartSec {
			teaserLen := eff.EndSec - eff.StartSec
			if teaserLen > 1.0 && teaserLen <= 8.0 {
				coldOpenOffset = teaserLen
			}
			break
		}
	}

	// 5. Gera arquivo de legenda vetorial .ass
	stamp := time.Now().Format("20060102_150405")
	safeClipID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, in.ClipID)
	exportFilename := fmt.Sprintf("niceclip_%s_%s.mp4", safeClipID, stamp)
	outVideoPath := filepath.Join(exportsDir, exportFilename)
	outASSPath := filepath.Join(exportsDir, fmt.Sprintf("niceclip_%s_%s.ass", safeClipID, stamp))

	audioOffset := in.ClipData.AudioOffsetSec
	if in.RenderRequest.AudioOffsetSec != nil {
		audioOffset = *in.RenderRequest.AudioOffsetSec
	}

	if len(captions) > 0 {
		_ = ass.WriteASSFile(outASSPath, captions, style, coldOpenOffset+audioOffset)
	}

	// 6. Monta o grafo filter_complex 1080x1920
	useBlurBg := true
	if in.RenderRequest.UseBlurBg != nil {
		useBlurBg = *in.RenderRequest.UseBlurBg
	}
	var facecam *models.FacecamBox
	if in.RenderRequest.Tracking != nil {
		if in.RenderRequest.Tracking.Facecam != nil {
			facecam = in.RenderRequest.Tracking.Facecam
		} else if in.RenderRequest.Tracking.FacecamBox != nil {
			facecam = in.RenderRequest.Tracking.FacecamBox
		}
	} else if in.ClipData.Tracking.Facecam != nil {
		facecam = in.ClipData.Tracking.Facecam
	} else if in.ClipData.Tracking.FacecamBox != nil {
		facecam = in.ClipData.Tracking.FacecamBox
	}
	if in.RenderRequest.FacecamStyle != nil && in.RenderRequest.FacecamStyle.Enabled != nil && !*in.RenderRequest.FacecamStyle.Enabled {
		facecam = nil
	}

	var vFilters []string
	if facecam != nil && facecam.Width > 0 && facecam.Height > 0 {
		// Layout Split 9:16: Topo Facecam (1080x640) + Base Gameplay (1080x1280)
		// Normaliza coordenadas da Facecam (referência 1920x1080 ou proporção 0..1) para evitar overflow em vídeos 720p/1080p
		rx, ry, rw, rh := facecam.X, facecam.Y, facecam.Width, facecam.Height
		if rw > 1.0 || rh > 1.0 {
			rx = rx / 1920.0
			ry = ry / 1080.0
			rw = rw / 1920.0
			rh = rh / 1080.0
		}
		rw = math.Max(0.10, math.Min(0.85, rw))
		rh = math.Max(0.10, math.Min(0.85, rh))
		rx = math.Max(0.0, math.Min(1.0-rw, rx))
		ry = math.Max(0.0, math.Min(1.0-rh, ry))

		vFilters = append(vFilters,
			fmt.Sprintf("[0:v]split=2[v_cam_src][v_game_src];"+
				"[v_cam_src]crop='iw*%.4f:ih*%.4f:iw*%.4f:ih*%.4f',scale=1080:640:force_original_aspect_ratio=increase,crop=1080:640[v_cam];"+
				"[v_game_src]scale=1080:1280:force_original_aspect_ratio=increase,crop=1080:1280[v_game];"+
				"[v_cam][v_game]vstack=inputs=2[v_base]",
				rw, rh, rx, ry,
			),
		)
	} else if useBlurBg {
		// Layout Fundo Blur 9:16 (1080x1920) + Gameplay 16:9 centralizado
		vFilters = append(vFilters,
			"[0:v]split=2[v_bg_src][v_fg_src];"+
				"[v_bg_src]scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920,boxblur=24:4,eq=brightness=-0.12[v_bg];"+
				"[v_fg_src]scale=1080:-2:force_original_aspect_ratio=decrease[v_fg];"+
				"[v_bg][v_fg]overlay=(W-w)/2:(H-h)/2[v_base]",
		)
	} else {
		vFilters = append(vFilters,
			"[0:v]scale=1080:1920:force_original_aspect_ratio=decrease,pad=1080:1920:(ow-iw)/2:(oh-ih)/2:black[v_base]",
		)
	}

	currentV := "[v_base]"
	stepIdx := 0
	for _, eff := range effects {
		sRel := math.Max(0, eff.StartSec)
		eRel := math.Min(durationSec, eff.EndSec)
		if eRel <= sRel {
			continue
		}
		nextV := fmt.Sprintf("[v_eff_%d]", stepIdx)
		switch eff.Type {
		case "rage-mode":
			vFilters = append(vFilters, fmt.Sprintf(
				"%seq=contrast=1.35:saturation=1.65:brightness=0.05:enable='between(t,%.2f,%.2f)'%s",
				currentV, sRel, eRel, nextV,
			))
			currentV = nextV
			stepIdx++
		case "vignette":
			vFilters = append(vFilters, fmt.Sprintf(
				"%svignette=PI/4:enable='between(t,%.2f,%.2f)'%s",
				currentV, sRel, eRel, nextV,
			))
			currentV = nextV
			stepIdx++
		case "color-grade":
			vFilters = append(vFilters, fmt.Sprintf(
				"%seq=contrast=1.15:saturation=1.25:enable='between(t,%.2f,%.2f)'%s",
				currentV, sRel, eRel, nextV,
			))
			currentV = nextV
			stepIdx++
		case "flash-cut":
			fEnd := math.Min(eRel, sRel+0.25)
			vFilters = append(vFilters, fmt.Sprintf(
				"%seq=brightness=0.55:contrast=1.3:enable='between(t,%.2f,%.2f)'%s",
				currentV, sRel, fEnd, nextV,
			))
			currentV = nextV
			stepIdx++
		}
	}

	// Queima a legenda vetorial .ass caso exista
	if len(captions) > 0 && fileExists(outASSPath) {
		escapedASS := EscapeFFmpegFilterPath(outASSPath)
		vFilters = append(vFilters, fmt.Sprintf("%ssubtitles='%s'[v_out]", currentV, escapedASS))
		currentV = "[v_out]"
	}

	filterComplex := strings.Join(vFilters, ";")

	// 7. Monta comando FFmpeg com telemetria em tempo real (-progress pipe:1)
	preferred := in.RenderRequest.RenderEngine
	if preferred == "" {
		preferred = "auto"
	}
	encoder := DetectBestEncoder(preferred)

	audioNorm := true
	if in.RenderRequest.AudioNormalize != nil {
		audioNorm = *in.RenderRequest.AudioNormalize
	}
	aFilters := BuildAudioFilterChain(audioOffset, audioNorm)

	runRender := func(currentEncoder string) error {
		args := BuildFFmpegArgs(startSec, durationSec, srcPath, filterComplex, currentV, currentEncoder, aFilters, outVideoPath)

		if onProgress != nil {
			onProgress(5.0, fmt.Sprintf("Iniciando FFmpeg (%s) em 1080x1920...", currentEncoder))
		}

		cmd := exec.Command("ffmpeg", args...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		var stderrBuf strings.Builder
		cmd.Stderr = &stderrBuf

		if err := cmd.Start(); err != nil {
			return fmt.Errorf("falha ao iniciar ffmpeg: %w", err)
		}

		totalUs := durationSec * 1_000_000.0
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "out_time_us=") || strings.HasPrefix(line, "out_time_ms=") {
				parts := strings.SplitN(line, "=", 2)
				if len(parts) == 2 {
					if us, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil && us >= 0 {
						pct := math.Min(98.0, math.Max(5.0, (us/totalUs)*95.0))
						if onProgress != nil {
							onProgress(math.Round(pct*10)/10, fmt.Sprintf("Renderizando MP4 9:16 (%.0f%%)...", pct))
						}
					}
				}
			}
		}

		if err := cmd.Wait(); err != nil {
			return fmt.Errorf("erro durante execução do FFmpeg (%s): %v | %s", currentEncoder, err, stderrBuf.String())
		}
		return nil
	}

	err := runRender(encoder)
	if err != nil && encoder == "h264_nvenc" {
		if onProgress != nil {
			onProgress(10.0, "NVENC falhou em tempo de execução, acionando fallback para libx264...")
		}
		encoder = "libx264"
		err = runRender(encoder)
	}
	if err != nil {
		return nil, err
	}

	if onProgress != nil {
		onProgress(100.0, "Exportação 9:16 concluída com sucesso!")
	}

	absOut, _ := filepath.Abs(outVideoPath)
	return &RenderOutput{
		ExportFilename: exportFilename,
		ExportURL:      "/media/exports/" + exportFilename,
		FullPath:       absOut,
		DurationSec:    durationSec,
		EncoderUsed:    encoder,
	}, nil
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

