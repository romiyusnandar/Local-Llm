# Local AI Lite

Studio AI lokal yang **super ringan, hemat RAM, single-binary**, dan bisa jalan di **PC (Linux/macOS/Windows)** maupun **Android (Termux)**.

## Arsitektur

- **Backend**: Pure Go (`net/http`, `0` external dependency, `CGO_ENABLED=0`, RAM idle ~10–15 MB)
- **Frontend**: Svelte 5 + Tailwind CSS v4 (di-embed langsung ke dalam binary Go lewat `//go:embed`, tanpa perlu Node.js saat runtime)
- **Engine Manager**:
  - **Mutual Exclusion**: otomatis mematikan engine berat lain saat engine baru dinyalakan
  - **Auto-Unload**: otomatis unload model setelah idle (default 5 menit) agar RAM/VRAM langsung lega
  - **KV Cache Quantization (`q8_0`)** default untuk memangkas pemakaian RAM di chat panjang
  - Siap diperluas untuk engine tambahan (STT `whisper.cpp`, TTS `piper`/`termux-tts`, Image `sd.cpp`)

## Cara Build

### 1. Build untuk PC (Linux/macOS)
```bash
make build
./dist/local-ai-lite
```

### 2. Cross-compile untuk Android / Termux (ARM64)
```bash
make build-android
```
Lalu copy file `dist/local-ai-lite-android-arm64` ke Termux:
```bash
chmod +x local-ai-lite-android-arm64
./local-ai-lite-android-arm64
```
Buka `http://localhost:1420` di browser HP.

### 3. Mode Development
Terminal 1 (Go backend):
```bash
make dev-backend
```
Terminal 2 (Svelte Vite dev server):
```bash
make dev-web
```

## Menyiapkan `llama-server`

Aplikasi ini otomatis mendeteksi `llama-server` dari `PATH` sistem (atau `~/.local-ai-lite/bin/llama-server`).

### Di Android / Termux:
```bash
pkg update && pkg install git cmake clang
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp && cmake -B build && cmake --build build --target llama-server -j$(nproc)
cp build/bin/llama-server $PREFIX/bin/
```

## Opsi CLI & Env

| Flag | Env | Default | Keterangan |
|---|---|---|---|
| `-host` | `HOST` | `127.0.0.1` | Gunakan `0.0.0.0` agar bisa diakses dari LAN |
| `-port` | `PORT` | `1420` | Port HTTP server |
| `-data` | `DATA_DIR` | `~/.local-ai-lite` | Lokasi simpan model `.gguf`, binary, settings, dan chat |
