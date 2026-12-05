<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';

  let { system, engines, backendInstall, variant = 'default', onRefreshStatus } = $props();

  let settings = $state({
    idle_timeout_minutes: 5,
    context_size: 4096,
    threads: 4,
    gpu_layers: 0,
    kv_cache_type: 'q8_0',
    device: '',
    llama_binary_path: '',
  });
  let saving = $state(false);
  let savedMsg = $state('');

  onMount(async () => {
    try {
      settings = await api.getSettings();
    } catch {
      // ignore
    }
  });

  async function save() {
    saving = true;
    savedMsg = '';
    try {
      settings = await api.updateSettings({
        ...settings,
        idle_timeout_minutes: Number(settings.idle_timeout_minutes),
        context_size: Number(settings.context_size),
        threads: Number(settings.threads),
        gpu_layers: Number(settings.gpu_layers),
      });
      savedMsg = 'Settings disimpan. Reload model agar perubahan engine berlaku.';
      onRefreshStatus?.();
    } finally {
      saving = false;
    }
  }
</script>

<div class="flex-1 overflow-y-auto p-4 sm:p-6">
  <div class="max-w-4xl mx-auto space-y-6">
    <div class="flex items-center justify-between">
      <div>
        <h1 class="text-lg font-semibold text-zinc-100">System & RAM Guard</h1>
        <p class="text-xs text-zinc-400 mt-0.5">
          Monitoring resource real-time & pengaturan efisiensi memori untuk PC / Android Termux.
        </p>
      </div>
      <div class="flex items-center gap-2">
        {#if variant && variant !== 'default'}
          <span class="px-2.5 py-1 rounded-full bg-sky-500/15 border border-sky-500/30 text-sky-300 text-xs font-mono">
            {variant}
          </span>
        {/if}
        {#if system?.is_termux}
          <span class="px-2.5 py-1 rounded-full bg-emerald-500/15 border border-emerald-500/30 text-emerald-300 text-xs font-mono">
            Android / Termux
          </span>
        {/if}
      </div>
    </div>

    <!-- System Cards -->
    {#if system}
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div class="p-4 rounded-xl bg-zinc-900/70 border border-zinc-800 space-y-2">
          <div class="flex justify-between text-xs text-zinc-400">
            <span>RAM Usage</span>
            <span class="font-mono text-zinc-200">{system.ram_percent}%</span>
          </div>
          <div class="h-2 rounded-full bg-zinc-800 overflow-hidden">
            <div
              class="h-full {system.ram_percent > 85 ? 'bg-rose-500' : 'bg-emerald-500'} transition-all"
              style="width: {system.ram_percent}%"
            ></div>
          </div>
          <div class="text-[11px] font-mono text-zinc-500">
            {system.ram_used_mb} MB / {system.ram_total_mb} MB (Free: {system.ram_free_mb} MB)
          </div>
        </div>

        <div class="p-4 rounded-xl bg-zinc-900/70 border border-zinc-800 space-y-2">
          <div class="flex justify-between text-xs text-zinc-400">
            <span>CPU ({system.cpu_cores} cores)</span>
            <span class="font-mono text-zinc-200">{system.cpu_percent}%</span>
          </div>
          <div class="h-2 rounded-full bg-zinc-800 overflow-hidden">
            <div class="h-full bg-sky-500 transition-all" style="width: {system.cpu_percent}%"></div>
          </div>
          <div class="text-[11px] font-mono text-zinc-500">
            Platform: {system.os}/{system.arch}
          </div>
        </div>

        <div class="p-4 rounded-xl bg-zinc-900/70 border border-zinc-800 space-y-2">
          <div class="flex justify-between text-xs text-zinc-400">
            <span>Server Overhead</span>
            <span class="font-mono text-emerald-400">{system.app_heap_mb} MB</span>
          </div>
          <div class="text-xs text-zinc-300 font-mono pt-1">
            {#if system.gpu?.available}
              GPU: {system.gpu.name} ({system.gpu.mem_used_mb}/{system.gpu.mem_total_mb} MB)
            {:else}
              GPU: CPU / Vulkan mode
            {/if}
          </div>
          <div class="text-[11px] font-mono text-zinc-500">
            Uptime: {system.uptime_seconds}s
          </div>
        </div>
      </div>
    {/if}

    <!-- Registered Engines -->
    <section class="p-4 rounded-xl bg-zinc-900/60 border border-zinc-800 space-y-3">
      <h2 class="text-xs font-semibold uppercase tracking-wider text-zinc-400">Engines</h2>
      {#each Object.values(engines || {}) as eng (eng.name)}
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2 text-xs p-3 rounded-lg bg-zinc-950/70 border border-zinc-800/80">
          <div>
            <div class="flex items-center gap-2">
              <span class="font-mono uppercase font-semibold text-zinc-100">{eng.name}</span>
              <span class="px-1.5 py-0.5 rounded text-[10px] font-mono {eng.running ? 'bg-emerald-500/20 text-emerald-300' : 'bg-zinc-800 text-zinc-400'}">
                {eng.running ? 'RUNNING' : eng.loading ? 'LOADING' : 'IDLE'}
              </span>
            </div>
            <div class="text-[11px] font-mono text-zinc-500 mt-1 break-all">
              Binary: {eng.binary_found ? eng.binary_path : 'Not found in PATH'}
            </div>
          </div>
          {#if eng.running}
            <div class="text-[11px] font-mono text-zinc-400">
              Idle: {eng.idle_seconds}s
            </div>
          {:else if eng.name === 'llm' && !eng.binary_found}
            <button
              onclick={() => api.installBackend().then(() => onRefreshStatus?.())}
              disabled={backendInstall?.active}
              class="px-3 py-1.5 rounded-lg bg-amber-400 hover:bg-amber-300 disabled:opacity-40 text-zinc-950 font-medium text-xs shrink-0"
            >
              {backendInstall?.active ? `${backendInstall.stage} (${backendInstall.percent || 0}%)` : 'Auto-Download'}
            </button>
          {/if}
        </div>
      {/each}
    </section>

    <!-- Tuning & Auto-Unload Settings -->
    <section class="p-4 rounded-xl bg-zinc-900/60 border border-zinc-800 space-y-4">
      <h2 class="text-xs font-semibold uppercase tracking-wider text-zinc-400">RAM Optimization Settings</h2>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
        <label class="space-y-1.5">
          <span class="text-zinc-300 block">Auto-Unload Idle Timeout (menit, 0 = mati)</span>
          <input
            type="number"
            min="0"
            max="120"
            bind:value={settings.idle_timeout_minutes}
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          />
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">Context Size (`-c`)</span>
          <select
            bind:value={settings.context_size}
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          >
            <option value={2048}>2048 (Ultra hemat RAM)</option>
            <option value={4096}>4096 (Default seimbang)</option>
            <option value={8192}>8192 (Chat panjang)</option>
            <option value={16384}>16384 (RAM besar)</option>
          </select>
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">KV Cache Quantization</span>
          <select
            bind:value={settings.kv_cache_type}
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          >
            <option value="q8_0">q8_0 (Hemat RAM ~50%, kualitas aman)</option>
            <option value="q4_0">q4_0 (Paling hemat RAM untuk HP)</option>
            <option value="f16">f16 (Default tanpa kompresi)</option>
          </select>
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">CPU Threads (`-t`, 0 = auto)</span>
          <input
            type="number"
            min="0"
            max="64"
            bind:value={settings.threads}
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          />
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">GPU Layers (`-ngl`, 0 = CPU, 99 = All GPU)</span>
          <input
            type="number"
            min="0"
            max="999"
            bind:value={settings.gpu_layers}
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          />
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">Compute Device (`--device`, opsional)</span>
          <input
            type="text"
            bind:value={settings.device}
            placeholder="Kosong = auto (Snapdragon: HTP0, GPUOpenCL, CPU)"
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          />
        </label>

        <label class="space-y-1.5">
          <span class="text-zinc-300 block">Custom `llama-server` Path (opsional)</span>
          <input
            type="text"
            bind:value={settings.llama_binary_path}
            placeholder="/data/data/com.termux/files/usr/bin/llama-server"
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-zinc-100"
          />
        </label>
      </div>

      <div class="flex items-center gap-3">
        <button
          onclick={save}
          disabled={saving}
          class="px-4 py-2 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-zinc-950 font-medium text-xs transition-colors"
        >
          {saving ? 'Saving...' : 'Save Settings'}
        </button>
        {#if savedMsg}
          <span class="text-xs text-emerald-400">{savedMsg}</span>
        {/if}
      </div>
    </section>
  </div>
</div>
