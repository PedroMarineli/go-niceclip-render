package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/pedro/go-niceclip-pkg/broker"
	"github.com/pedro/go-niceclip-pkg/models"
	"github.com/pedro/go-niceclip-pkg/store"
	"github.com/pedro/go-niceclip-render/internal/ffmpeg"
)

type RenderService struct {
	store  *store.Store
	broker *broker.Broker
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8001"
	}

	st := store.NewStore(os.Getenv("DATA_DIR"))
	br := broker.NewBroker(os.Getenv("REDIS_ADDR"))
	br.StartHeartbeat("render")

	svc := &RenderService{
		store:  st,
		broker: br,
	}

	// Inicia worker loop consumindo a fila Redis niceclip:queue:render
	go svc.runQueueWorker()

	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "alive",
			"service": "go-niceclip-render",
		})
	})
	mux.HandleFunc("/internal/render", svc.handleInternalRender)

	log.Printf("🎬 go-niceclip-render v4.0 ativo (Fila Redis: %s | HTTP: :%s)", broker.QueueRender, port)
	if err := http.ListenAndServe("0.0.0.0:"+port, mux); err != nil {
		log.Fatalf("Erro fatal no servidor go-niceclip-render: %v", err)
	}
}

func (s *RenderService) runQueueWorker() {
	for {
		qm, err := s.broker.Pop(broker.QueueRender, 5)
		if err != nil || qm == nil {
			continue
		}
		rawBytes, _ := json.Marshal(qm.Payload)
		var job models.RenderJobPayload
		if err := json.Unmarshal(rawBytes, &job); err != nil {
			log.Printf("[render-worker] Payload inválido: %v", err)
			continue
		}
		if job.RenderID == "" {
			job.RenderID = qm.JobID
		}
		log.Printf("[render-worker] Iniciando renderização do corte %s (render_id=%s)", job.ClipID, job.RenderID)
		res := s.processRenderJob(job)
		s.broker.PublishRenderResult(res)
	}
}

func (s *RenderService) processRenderJob(job models.RenderJobPayload) models.RenderResultEvent {
	emitProgress := func(pct float64, msg string) {
		status := models.StatusAnalyzing
		if pct >= 100.0 {
			status = models.StatusCompleted
		}
		// Publica progresso no Redis Pub/Sub tanto para o clip_id quanto para o job_id
		s.broker.PublishProgress(models.NewProgressEvent(job.ClipID, status, pct, "Renderizando MP4 9:16", msg))
		if job.JobID != "" && job.JobID != job.ClipID {
			s.broker.PublishProgress(models.NewProgressEvent(job.JobID, status, pct, "Renderizando MP4 9:16", msg))
		}
	}

	out, err := ffmpeg.ExecuteRender(ffmpeg.RenderInput{
		RenderID:      job.RenderID,
		ClipID:        job.ClipID,
		JobID:         job.JobID,
		DataDir:       s.store.DataDir,
		SrcVideoPath:  job.SrcVideoPath,
		ClipData:      job.ClipData,
		RenderRequest: job.RenderRequest,
	}, emitProgress)

	if err != nil {
		log.Printf("[render-worker] Falha ao renderizar %s: %v", job.ClipID, err)
		s.broker.PublishProgress(models.NewProgressEvent(job.ClipID, models.StatusFailed, 0, "Erro no Render", err.Error()))
		return models.RenderResultEvent{
			RenderID: job.RenderID,
			ClipID:   job.ClipID,
			JobID:    job.JobID,
			Success:  false,
			Error:    err.Error(),
		}
	}

	log.Printf("[render-worker] MP4 9:16 concluído: %s (%.2fs)", out.ExportFilename, out.DurationSec)
	return models.RenderResultEvent{
		RenderID:       job.RenderID,
		ClipID:         job.ClipID,
		JobID:          job.JobID,
		Success:        true,
		ExportFilename: out.ExportFilename,
		ExportURL:      out.ExportURL,
		FullPath:       out.FullPath,
		DurationSec:    out.DurationSec,
	}
}

func (s *RenderService) handleInternalRender(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"detail":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var job models.RenderJobPayload
	if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
		http.Error(w, fmt.Sprintf(`{"detail":"%s"}`, err.Error()), http.StatusBadRequest)
		return
	}
	if job.RenderID == "" {
		job.RenderID = fmt.Sprintf("render_%s_%x", job.ClipID, time.Now().UnixNano()%0xffffff)
	}
	res := s.processRenderJob(job)
	w.Header().Set("Content-Type", "application/json")
	if !res.Success {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": res.Error})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"render_id":       res.RenderID,
		"clip_id":         res.ClipID,
		"export_filename": res.ExportFilename,
		"export_url":      res.ExportURL,
		"download_url":    res.ExportURL,
		"full_path":       res.FullPath,
		"duration_sec":    res.DurationSec,
	})
}

