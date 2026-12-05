<script>
  let {
    activeTab,
    onSelectTab,
    chats = [],
    activeChatId,
    onSelectChat,
    onNewChat,
    onDeleteChat,
    mobileOpen = false,
    onCloseMobile,
  } = $props();

  const navItems = [
    { id: 'chat', label: 'Chat' },
    { id: 'models', label: 'Models' },
    { id: 'system', label: 'System' },
  ];

  function pickTab(id) {
    onSelectTab(id);
    onCloseMobile?.();
  }

  function pickChat(id) {
    onSelectChat(id);
    onCloseMobile?.();
  }
</script>

{#if mobileOpen}
  <button
    onclick={onCloseMobile}
    class="fixed inset-0 bg-black/60 z-30 lg:hidden"
    aria-label="Close Sidebar"
  ></button>
{/if}

<aside
  class="fixed lg:static inset-y-0 left-0 z-40 w-64 shrink-0 bg-zinc-950 border-r border-zinc-800/80 flex flex-col transition-transform duration-150 {mobileOpen
    ? 'translate-x-0'
    : '-translate-x-full lg:translate-x-0'}"
>
  <!-- Brand -->
  <div class="h-13 px-4 border-b border-zinc-800/80 flex items-center justify-between">
    <div class="flex items-center gap-2">
      <div class="w-6 h-6 rounded-md bg-emerald-500/15 border border-emerald-500/40 flex items-center justify-center text-emerald-400 text-xs font-bold">
        AI
      </div>
      <span class="font-semibold text-sm tracking-tight text-zinc-100">Local AI Lite</span>
    </div>
    <span class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-zinc-900 text-zinc-400 border border-zinc-800">
      Go
    </span>
  </div>

  <!-- Navigation -->
  <nav class="p-2.5 space-y-1 border-b border-zinc-800/80">
    {#each navItems as item}
      <button
        onclick={() => pickTab(item.id)}
        class="w-full text-left px-3 py-2 rounded-lg text-sm font-medium transition-colors {activeTab === item.id
          ? 'bg-zinc-800/90 text-zinc-100'
          : 'text-zinc-400 hover:text-zinc-200 hover:bg-zinc-900'}"
      >
        {item.label}
      </button>
    {/each}
  </nav>

  <!-- Chat History -->
  <div class="flex-1 overflow-y-auto p-2.5 flex flex-col gap-1.5">
    <div class="flex items-center justify-between px-1.5 py-1">
      <span class="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">Conversations</span>
      <button
        onclick={() => {
          onNewChat();
          onCloseMobile?.();
        }}
        class="text-xs px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25 border border-emerald-500/30 transition-colors"
      >
        + New
      </button>
    </div>

    {#if chats.length === 0}
      <p class="text-xs text-zinc-600 px-2 py-3">No saved chats yet.</p>
    {:else}
      {#each chats as c (c.id)}
        <div
          class="group flex items-center justify-between gap-1 rounded-lg px-2.5 py-2 text-xs transition-colors {activeChatId === c.id && activeTab === 'chat'
            ? 'bg-zinc-800/80 text-zinc-100'
            : 'text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200'}"
        >
          <button
            onclick={() => pickChat(c.id)}
            class="flex-1 text-left truncate"
            title={c.title}
          >
            {c.title}
          </button>
          <button
            onclick={(e) => {
              e.stopPropagation();
              onDeleteChat(c.id);
            }}
            class="opacity-0 group-hover:opacity-100 text-zinc-500 hover:text-rose-400 px-1"
            title="Delete chat"
          >
            &times;
          </button>
        </div>
      {/each}
    {/if}
  </div>

  <!-- Extensible roadmap note -->
  <div class="p-3 border-t border-zinc-800/80 text-[11px] text-zinc-500">
    Engine-ready: LLM &middot; <span class="text-zinc-600">STT / TTS / Img</span>
  </div>
</aside>
