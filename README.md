# go-niceclip-render 🎬

Microsserviço em Go de **Renderização Vertical 9:16 (`1080x1920`) com FFmpeg GPU/CPU e Gerador Vetorial SubStation Alpha (`.ass`) Karaokê**.

## Recursos
- Geração nativa de legendas `.ass` (`PlayResX: 1080`, `PlayResY: 1920`) com destaque palavra por palavra e animações `pop-in`/`bounce`/`fade`.
- Composição `filter_complex`: Split Facecam 9:16 ou Fundo Blur (`boxblur`), efeitos visuais (`rage-mode`, `vignette`, `color-grade`, `flash-cut`) e normalização de áudio EBU R128 (`loudnorm`).
- Leitura em tempo real do `-progress pipe:1` do FFmpeg e publicação de eventos `0% -> 100%` no Redis Pub/Sub (`niceclip:events`).

