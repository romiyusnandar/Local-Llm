<script>
  let { system, llm, onToggleMenu, onUnload } = $props();
</script>

<header class="h-13 shrink-0 border-b border-zinc-800/80 bg-zinc-950/90 backdrop-blur px-3 sm:px-4 flex items-center justify-between gap-2">
  <div class="flex items-center gap-2.5 min-w-0">
    <button
      onclick={onToggleMenu}
      class="lg:hidden p-1.5 rounded-lg text-zinc-400 hover:text-zinc-100 hover:bg-zinc-800"
      aria-label="Toggle Menu"
    >
      <svg class="w-5 h-5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" d="M4 6h16M4 12h16M4 18h16" />
      </svg>
    </button>

    <div class="flex items-center gap-2 min-w-0">
      <span
        class="w-2 h-2 rounded-full shrink-0 {llm?.running
          ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]'
          : llm?.loading
            ? 'bg-amber-400 animate-pulse'
            : 'bg-zinc-600'}"
      ></span>
      <span class="text-xs sm:text-sm font-medium truncate text-zinc-200">
        {#if llm?.loading}
          Loading {llm.active_model}...
        {:else if llm?.running}
          {llm.active_model}
        {:else}
          No model loaded
        {/if}
      </span>
      {#if llm?.running}
        <button
          onclick={onUnload}
          class="text-[11px] px-2 py-0.5 rounded bg-zinc-800 hover:bg-rose-500/20 hover:text-rose-300 text-zinc-400 border border-zinc-700/70 transition-colors shrink-0"
          title="Unload model to free RAM"
        >
          Unload
        </button>
      {/if}
    </div>
  </div>

  <!-- Compact live telemetry -->
  {#if system}
    <div class="flex items-center gap-2 sm:gap-3 text-[11px] font-mono text-zinc-400 shrink-0">
      <div class="hidden sm:flex items-center gap-1.5">
        <span class="text-zinc-500">CPU</span>
        <span class="text-zinc-200">{system.cpu_percent}%</span>
      </div>
      <div class="flex items-center gap-1.5">
        <span class="text-zinc-500">RAM</span>
        <span class="{system.ram_percent > 85 ? 'text-rose-400' : 'text-zinc-200'}">
          {(system.ram_used_mb / 1024).toFixed(1)}/{(system.ram_total_mb / 1024).toFixed(1)}G
        </span>
      </div>
      <div class="hidden md:flex items-center gap-1.5">
        <span class="text-zinc-500">APP</span>
        <span class="text-emerald-400">{system.app_heap_mb}M</span>
      </div>
    </div>
  {/if}
</header>
