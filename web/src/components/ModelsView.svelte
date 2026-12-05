<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, formatBytes } from '../lib/api.js';

  let { llm, backendInstall, onRefreshStatus } = $props();

  let localModels = $state([]);
  let catalog = $state([]);
  let download = $state({ active: false });
  let customUrl = $state('');
  let customName = $state('');
  let busyModel = $state('');
  let notice = $state('');
  let err = $state('');
  let pollTimer = null;

  async function refresh() {
    try {
      const data = await api.getModels();
      localModels = data.local || [];
      catalog = data.catalog || [];
      download = data.download || { active: false };
    } catch (e) {
      err = e.message;
    }
  }

  onMount(() => {
    refresh();
    pollTimer = setInterval(async () => {
      if (download.active) {
        const p = await api.getDownloadProgress().catch(() => null);
        if (p) {
          download = p;
          if (!p.active) refresh();
        }
      }
    }, 800);
  });

  onDestroy(() => {
    if (pollTimer) clearInterval(pollTimer);
  });

  async function loadModel(filename) {
    err = '';
    notice = '';
    busyModel = filename;
    try {
      await api.loadLLM(filename);
      notice = `Model ${filename} aktif.`;
      onRefreshStatus?.();
    } catch (e) {
      err = e.message;
    } finally {
      busyModel = '';
    }
  }

  async function unloadModel() {
    err = '';
    await api.unloadLLM();
    onRefreshStatus?.();
  }

  async function removeModel(filename) {
    if (!confirm(`Hapus model ${filename}?`)) return;
    err = '';
    try {
      await api.deleteModel(filename);
      await refresh();
      onRefreshStatus?.();
    } catch (e) {
      err = e.message;
    }
  }

  async function downloadModel(url, filename = '') {
    err = '';
    notice = '';
    try {
      download = await api.startDownload(url, filename);
    } catch (e) {
      err = e.message;
    }
  }

  async function cancelDl() {
    await api.cancelDownload();
    await refresh();
  }
  async function startBackendInstall() {
    err = '';
    try {
      await api.installBackend();
      onRefreshStatus?.();
    } catch (e) {
      err = e.message;
    }
  }

  async function cancelBackendInstall() {
    await api.cancelBackendInstall().catch(() => {});
    onRefreshStatus?.();
  }
</script>

<div class="flex-1 overflow-y-auto p-4 sm:p-6">
  <div class="max-w-4xl mx-auto space-y-6">
    <div>
      <h1 class="text-lg font-semibold text-zinc-100">Model Manager</h1>
      <p class="text-xs text-zinc-400 mt-0.5">
        Kelola model GGUF lokal. Hanya 1 engine berat yang aktif sekaligus untuk menghemat RAM.
      </p>
    </div>

    {#if backendInstall?.active}
      <div class="p-4 rounded-xl bg-zinc-900 border border-amber-500/40 space-y-2">
        <div class="flex items-center justify-between gap-2 text-xs">
          <span class="font-medium text-amber-200 truncate">
            {#if backendInstall.stage === 'resolving'}
              Mencari versi terbaru llama-server...
            {:else if backendInstall.stage === 'extracting'}
              Mengekstrak {backendInstall.asset_name}...
            {:else}
              Downloading {backendInstall.asset_name || 'llama-server'}...
            {/if}
          </span>
          <button
            onclick={cancelBackendInstall}
            class="px-2.5 py-1 rounded bg-rose-500/20 text-rose-300 hover:bg-rose-500/30 shrink-0"
          >
            Cancel
          </button>
        </div>
        <div class="w-full h-2 rounded-full bg-zinc-800 overflow-hidden">
          <div
            class="h-full bg-amber-400 transition-all duration-300"
            style="width: {backendInstall.percent || 5}%"
          ></div>
        </div>
        {#if backendInstall.stage === 'downloading'}
          <div class="flex justify-between text-[11px] font-mono text-zinc-400">
            <span>{formatBytes(backendInstall.downloaded)} / {backendInstall.total ? formatBytes(backendInstall.total) : '?'} ({backendInstall.percent || 0}%)</span>
            <span>{formatBytes(backendInstall.speed_bps)}/s</span>
          </div>
        {/if}
      </div>
    {:else if !llm?.binary_found}
      <div class="p-3.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-200 text-xs flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="leading-relaxed">
          <strong>llama-server belum terpasang.</strong>
          {#if backendInstall?.error}
            <span class="text-rose-300 block mt-0.5">Error terakhir: {backendInstall.error}</span>
          {:else}
            Klik tombol di samping untuk download otomatis sesuai OS/arsitektur perangkat ini.
          {/if}
        </div>
        <button
          onclick={startBackendInstall}
          class="px-3.5 py-2 rounded-lg bg-amber-400 hover:bg-amber-300 text-zinc-950 font-medium text-xs shrink-0 transition-colors"
        >
          Auto-Download llama-server
        </button>
      </div>
    {/if}

    {#if err}
      <div class="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 text-xs">{err}</div>
    {/if}
    {#if notice}
      <div class="p-3 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs">{notice}</div>
    {/if}

    <!-- Active Download Progress -->
    {#if download.active}
      <div class="p-4 rounded-xl bg-zinc-900 border border-emerald-500/30 space-y-2.5">
        <div class="flex items-center justify-between gap-2 text-xs">
          <span class="font-medium text-zinc-100 truncate">Downloading {download.filename}</span>
          <button
            onclick={cancelDl}
            class="px-2.5 py-1 rounded bg-rose-500/20 text-rose-300 hover:bg-rose-500/30 shrink-0"
          >
            Cancel
          </button>
        </div>
        <div class="w-full h-2 rounded-full bg-zinc-800 overflow-hidden">
          <div
            class="h-full bg-emerald-500 transition-all duration-300"
            style="width: {download.percent || 0}%"
          ></div>
        </div>
        <div class="flex justify-between text-[11px] font-mono text-zinc-400">
          <span>{formatBytes(download.downloaded)} / {download.total ? formatBytes(download.total) : '?'} ({download.percent || 0}%)</span>
          <span>{formatBytes(download.speed_bps)}/s</span>
        </div>
      </div>
    {/if}

    <!-- Installed Local Models -->
    <section class="space-y-2.5">
      <h2 class="text-xs font-semibold uppercase tracking-wider text-zinc-400">Installed Models ({localModels.length})</h2>
      {#if localModels.length === 0}
        <div class="p-5 rounded-xl bg-zinc-900/50 border border-zinc-800 text-xs text-zinc-500 text-center">
          Belum ada file .gguf terpasang. Download dari katalog di bawah atau masukkan file .gguf ke folder models.
        </div>
      {:else}
        <div class="space-y-2">
          {#each localModels as m (m.filename)}
            {@const isActive = llm?.running && llm?.active_model === m.filename}
            <div class="p-3.5 rounded-xl bg-zinc-900/80 border {isActive ? 'border-emerald-500/50' : 'border-zinc-800'} flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="text-sm font-medium text-zinc-100 truncate">{m.filename}</span>
                  {#if isActive}
                    <span class="text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 font-mono">ACTIVE</span>
                  {/if}
                </div>
                <div class="text-xs font-mono text-zinc-500 mt-0.5">{formatBytes(m.size_bytes)}</div>
              </div>
              <div class="flex items-center gap-2 shrink-0">
                {#if isActive}
                  <button
                    onclick={unloadModel}
                    class="px-3 py-1.5 rounded-lg bg-zinc-800 hover:bg-zinc-700 text-zinc-200 text-xs font-medium"
                  >
                    Unload
                  </button>
                {:else}
                  <button
                    onclick={() => loadModel(m.filename)}
                    disabled={busyModel !== '' || !llm?.binary_found}
                    class="px-3 py-1.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 disabled:opacity-40 text-zinc-950 text-xs font-medium"
                  >
                    {busyModel === m.filename ? 'Loading...' : 'Load'}
                  </button>
                {/if}
                <button
                  onclick={() => removeModel(m.filename)}
                  class="px-2.5 py-1.5 rounded-lg bg-zinc-800/80 hover:bg-rose-500/20 text-zinc-400 hover:text-rose-300 text-xs"
                >
                  Delete
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Curated Lightweight Catalog -->
    <section class="space-y-2.5">
      <h2 class="text-xs font-semibold uppercase tracking-wider text-zinc-400">Lightweight Catalog (PC & Android Ready)</h2>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        {#each catalog as item (item.id)}
          <div class="p-4 rounded-xl bg-zinc-900/60 border border-zinc-800 flex flex-col justify-between gap-3">
            <div>
              <div class="flex items-start justify-between gap-2">
                <h3 class="text-sm font-medium text-zinc-100">{item.name}</h3>
                <span class="text-[11px] font-mono text-zinc-400 shrink-0">{item.size_label}</span>
              </div>
              <p class="text-[11px] text-emerald-400/90 font-mono mt-0.5">{item.ram_hint}</p>
              <p class="text-xs text-zinc-400 mt-1.5">{item.description}</p>
            </div>
            <div>
              {#if item.installed}
                <span class="inline-block text-xs text-emerald-400 font-medium">Installed</span>
              {:else}
                <button
                  onclick={() => downloadModel(item.url, item.filename)}
                  disabled={download.active}
                  class="px-3 py-1.5 rounded-lg bg-zinc-800 hover:bg-emerald-500 hover:text-zinc-950 disabled:opacity-40 text-zinc-200 text-xs font-medium transition-colors"
                >
                  Download
                </button>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </section>

    <!-- Custom URL -->
    <section class="p-4 rounded-xl bg-zinc-900/60 border border-zinc-800 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider text-zinc-400">Download from Custom GGUF URL</h2>
      <div class="flex flex-col sm:flex-row gap-2">
        <input
          bind:value={customUrl}
          placeholder="https://huggingface.co/.../model.gguf"
          class="flex-1 rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-xs text-zinc-100 focus:outline-none focus:border-emerald-500/60"
        />
        <input
          bind:value={customName}
          placeholder="Optional filename.gguf"
          class="sm:w-48 rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-xs text-zinc-100 focus:outline-none focus:border-emerald-500/60"
        />
        <button
          onclick={() => {
            if (customUrl.trim()) {
              downloadModel(customUrl.trim(), customName.trim());
              customUrl = '';
              customName = '';
            }
          }}
          disabled={download.active || !customUrl.trim()}
          class="px-4 py-2 rounded-lg bg-emerald-500 hover:bg-emerald-400 disabled:opacity-40 text-zinc-950 text-xs font-medium shrink-0"
        >
          Download
        </button>
      </div>
    </section>
  </div>
</div>
