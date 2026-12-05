# Local AI Lite

Studio AI lokal yang **super ringan, hemat RAM, single-binary (~5.7 MB)**, dan bisa jalan di **PC (Linux/macOS/Windows)** maupun **Android (Termux)** tanpa perlu install Node.js atau Python.

## Arsitektur

- **Backend**: Pure Go (`net/http`, `0` external dependency, `CGO_ENABLED=0`, RAM heap idle ~1–15 MB)
- **Frontend**: Svelte 5 + Tailwind CSS v4 (~34 KB gzip, di-embed langsung ke dalam binary Go via `//go:embed`)
- **Engine Manager**:
  - **Mutual Exclusion**: otomatis mematikan engine berat lain saat engine baru dinyalakan
  - **Auto-Unload**: otomatis unload model setelah idle (default 5 menit) agar RAM/VRAM langsung lega
  - **KV Cache Quantization (`q8_0`)** default untuk memangkas pemakaian RAM di chat panjang
  - Siap diperluas untuk engine tambahan (STT `whisper.cpp`, TTS `piper`/`termux-tts`, Image `sd.cpp`)

---

## Opsi 1: Langsung Pakai Binary Siap Jalan (Rekomendasi)

Tidak perlu install Go atau Node.js — tinggal copy-paste perintah di bawah sesuai perangkatmu (mengambil build terbaru dari halaman [GitHub Releases](https://github.com/romiyusnandar/Local-Llm/releases)):

### Android / Termux — Universal (Semua HP: MediaTek, Exynos, Tensor, Snapdragon)
```bash
curl -fL https://github.com/romiyusnandar/Local-Llm/releases/latest/download/local-ai-lite-android-universal -o local-ai-lite && chmod +x local-ai-lite && ./local-ai-lite
```

### Android / Termux — Snapdragon (Akselerasi Adreno GPU OpenCL & Hexagon NPU)
```bash
curl -fL https://github.com/romiyusnandar/Local-Llm/releases/latest/download/local-ai-lite-android-snapdragon -o local-ai-lite && chmod +x local-ai-lite && ./local-ai-lite
```

### Linux (x86_64)
```bash
curl -fL https://github.com/romiyusnandar/Local-Llm/releases/latest/download/local-ai-lite-linux-amd64 -o local-ai-lite && chmod +x local-ai-lite && ./local-ai-lite
```

### macOS (Apple Silicon / ARM64)
```bash
curl -fL https://github.com/romiyusnandar/Local-Llm/releases/latest/download/local-ai-lite-darwin-arm64 -o local-ai-lite && chmod +x local-ai-lite && ./local-ai-lite
```

### Windows (PowerShell)
```powershell
Invoke-WebRequest -Uri "https://github.com/romiyusnandar/Local-Llm/releases/latest/download/local-ai-lite-windows-amd64.exe" -OutFile "local-ai-lite.exe"; .\local-ai-lite.exe
```

Setelah jalan, buka **`http://127.0.0.1:1420`** di browser.

---

## Opsi 2: Build Sendiri dari Source

Prasyarat: **Go 1.22+** dan **Node.js 20+** (hanya untuk build frontend).

### Build untuk PC (Linux / macOS)
```bash
git clone https://github.com/romiyusnandar/Local-Llm.git
cd Local-Llm
make build
./dist/local-ai-lite
```

### Cross-compile untuk Android / Termux (ARM64) dari PC
```bash
git clone https://github.com/romiyusnandar/Local-Llm.git
cd Local-Llm
make build-android
```
Hasilnya ada di `dist/local-ai-lite-android-universal` dan `dist/local-ai-lite-android-snapdragon` — tinggal salin salah satu ke HP lalu jalankan di Termux:
```bash
chmod +x local-ai-lite-android-universal
./local-ai-lite-android-universal
```

### Mode Development (Hot-Reload)
Terminal 1 (Go backend):
```bash
make dev-backend
```
Terminal 2 (Svelte Vite dev server):
```bash
make dev-web
```

---

## Menyiapkan `llama-server` (Otomatis!)

Saat dijalankan pertama kali, jika `llama-server` belum ada di `PATH` atau `~/.local-ai-lite/bin/`, **Local AI Lite akan otomatis mengunduh dan mengekstrak `llama-server`** sesuai OS & arsitektur perangkatmu (termasuk **Linux x64/Vulkan, Windows x64/Vulkan, macOS ARM64/x64, dan Android/Termux ARM64**). Progress unduhan bisa dipantau langsung di tab **Models**.

Jika ingin menonaktifkan auto-download (misalnya mode offline penuh atau pakai binary hasil compile sendiri), jalankan dengan `-no-auto-install`.

### Opsional: Compile Manual di Android / Termux
```bash
pkg update && pkg install -y git cmake clang
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp && cmake -B build && cmake --build build --target llama-server -j$(nproc)
cp build/bin/llama-server $PREFIX/bin/
```

---

## Opsi CLI, Env & Akses LAN

| Flag | Env | Default | Keterangan |
|---|---|---|---|
| `-host` | `HOST` | `127.0.0.1` | Gunakan `0.0.0.0` agar bisa diakses dari HP/laptop lain di WiFi sama |
| `-port` | `PORT` | `1420` | Port HTTP server |
| `-data` | `DATA_DIR` | `~/.local-ai-lite` | Lokasi simpan model `.gguf`, binary, settings, dan chat |
| `-no-auto-install` | — | `false` | Matikan auto-download `llama-server` saat startup |

Contoh akses dari perangkat lain di jaringan WiFi yang sama:
```bash
./local-ai-lite -host 0.0.0.0 -port 1420
```
