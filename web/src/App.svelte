<script>
  import { onMount, onDestroy } from 'svelte';
  import { api } from './lib/api.js';
  import Sidebar from './components/Sidebar.svelte';
  import TopBar from './components/TopBar.svelte';
  import ChatView from './components/ChatView.svelte';
  import ModelsView from './components/ModelsView.svelte';
  import SystemView from './components/SystemView.svelte';

  let activeTab = $state('chat');
  let mobileMenuOpen = $state(false);
  let system = $state(null);
  let engines = $state({});
  let backendInstall = $state({ active: false });
  let variant = $state('default');
  let chats = $state([]);
  let conversation = $state({ id: '', title: '', model: '', messages: [] });

  let statusTimer = null;

  async function refreshStatus() {
    try {
      const data = await api.getSystemStats();
      system = data.system;
      engines = data.engines || {};
      backendInstall = data.backend_install || { active: false };
      variant = data.variant || 'default';
    } catch {
      // backend might be restarting
    }
  }

  async function refreshChats() {
    try {
      chats = await api.listChats();
    } catch {
      chats = [];
    }
  }

  async function selectChat(id) {
    try {
      conversation = await api.getChat(id);
      activeTab = 'chat';
    } catch {
      // ignore
    }
  }

  function newChat() {
    conversation = { id: '', title: '', model: '', messages: [] };
    activeTab = 'chat';
  }

  async function deleteChat(id) {
    await api.deleteChat(id).catch(() => {});
    if (conversation.id === id) {
      newChat();
    }
    await refreshChats();
  }

  async function unloadLLM() {
    await api.unloadLLM().catch(() => {});
    await refreshStatus();
  }

  onMount(() => {
    refreshStatus();
    refreshChats();
    statusTimer = setInterval(refreshStatus, 2500);
  });

  onDestroy(() => {
    if (statusTimer) clearInterval(statusTimer);
  });
</script>

<div class="h-dvh w-screen overflow-hidden flex bg-zinc-950 text-zinc-100">
  <Sidebar
    {activeTab}
    onSelectTab={(t) => (activeTab = t)}
    {chats}
    activeChatId={conversation.id}
    onSelectChat={selectChat}
    onNewChat={newChat}
    onDeleteChat={deleteChat}
    mobileOpen={mobileMenuOpen}
    onCloseMobile={() => (mobileMenuOpen = false)}
  />

  <div class="flex-1 flex flex-col min-w-0 min-h-0">
    <TopBar
      {system}
      llm={engines.llm}
      onToggleMenu={() => (mobileMenuOpen = !mobileMenuOpen)}
      onUnload={unloadLLM}
    />

    {#if activeTab === 'chat'}
      <ChatView
        bind:conversation
        llm={engines.llm}
        onSaved={refreshChats}
        onGoModels={() => (activeTab = 'models')}
      />
    {:else if activeTab === 'models'}
      <ModelsView llm={engines.llm} {backendInstall} onRefreshStatus={refreshStatus} />
    {:else if activeTab === 'system'}
      <SystemView {system} {engines} {backendInstall} {variant} onRefreshStatus={refreshStatus} />
    {/if}
  </div>
</div>
