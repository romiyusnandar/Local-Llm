<script>
  import { api } from '../lib/api.js';
  import { renderMarkdown } from '../lib/markdown.js';

  let {
    conversation = $bindable(),
    llm,
    onSaved,
    onGoModels,
  } = $props();

  let input = $state('');
  let streaming = $state(false);
  let errorMsg = $state('');
  let abortCtrl = null;
  let listEl = $state(null);

  function scrollToBottom() {
    if (listEl) {
      requestAnimationFrame(() => {
        listEl.scrollTop = listEl.scrollHeight;
      });
    }
  }

  $effect(() => {
    // Scroll whenever message count changes
    conversation?.messages?.length;
    scrollToBottom();
  });

  async function send() {
    const text = input.trim();
    if (!text || streaming) return;
    if (!llm?.running) {
      errorMsg = 'Belum ada model aktif. Buka tab Models untuk load model terlebih dahulu.';
      return;
    }

    errorMsg = '';
    input = '';
    const now = Date.now();
    const userMsg = { role: 'user', content: text, created_at: now };
    const assistantMsg = { role: 'assistant', content: '', created_at: now };

    conversation.messages = [...conversation.messages, userMsg, assistantMsg];
    conversation.model = llm.active_model || '';
    scrollToBottom();

    streaming = true;
    abortCtrl = new AbortController();

    try {
      const payloadMsgs = conversation.messages.slice(0, -1);
      await api.streamChat({
        messages: payloadMsgs,
        signal: abortCtrl.signal,
        onToken(chunk) {
          const lastIdx = conversation.messages.length - 1;
          conversation.messages[lastIdx].content += chunk;
          scrollToBottom();
        },
      });
    } catch (err) {
      if (err.name !== 'AbortError') {
        errorMsg = err.message;
      }
    } finally {
      streaming = false;
      abortCtrl = null;
      try {
        const saved = await api.saveChat(conversation);
        conversation.id = saved.id;
        conversation.title = saved.title;
        onSaved?.();
      } catch {
        // non-fatal
      }
    }
  }

  function stop() {
    abortCtrl?.abort();
  }

  function onKeyDown(e) {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  }
</script>

<div class="flex-1 flex flex-col min-h-0">
  <!-- Messages -->
  <div bind:this={listEl} class="flex-1 overflow-y-auto px-3 sm:px-6 py-4 space-y-4">
    {#if conversation.messages.length === 0}
      <div class="h-full flex flex-col items-center justify-center text-center max-w-md mx-auto py-12">
        <div class="w-11 h-11 rounded-2xl bg-emerald-500/10 border border-emerald-500/30 flex items-center justify-center text-emerald-400 font-bold mb-4">
          AI
        </div>
        <h2 class="text-lg font-semibold text-zinc-100">Local AI Lite</h2>
        <p class="text-sm text-zinc-400 mt-1.5 leading-relaxed">
          Chat 100% lokal & hemat RAM. Model otomatis di-unload saat idle untuk menjaga memori PC maupun Android.
        </p>
        {#if !llm?.running}
          <button
            onclick={onGoModels}
            class="mt-5 px-4 py-2 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-zinc-950 font-medium text-sm transition-colors"
          >
            Pilih / Download Model
          </button>
        {/if}
      </div>
    {:else}
      <div class="max-w-3xl mx-auto space-y-4">
        {#each conversation.messages as msg, i (i)}
          <div class="flex {msg.role === 'user' ? 'justify-end' : 'justify-start'}">
            <div
              class="max-w-[90%] sm:max-w-[82%] rounded-2xl px-4 py-2.5 text-sm leading-relaxed {msg.role === 'user'
                ? 'bg-emerald-600/20 border border-emerald-500/30 text-zinc-100'
                : 'bg-zinc-900/90 border border-zinc-800 text-zinc-200'}"
            >
              {#if msg.role === 'user'}
                <p class="whitespace-pre-wrap break-words">{msg.content}</p>
              {:else if msg.content}
                <div class="md-body break-words">{@html renderMarkdown(msg.content)}</div>
              {:else if streaming}
                <span class="inline-block w-2 h-4 bg-emerald-400 animate-pulse rounded-xs"></span>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Error bar -->
  {#if errorMsg}
    <div class="px-4 py-2 bg-rose-500/10 border-t border-rose-500/30 text-rose-300 text-xs flex items-center justify-between">
      <span>{errorMsg}</span>
      <button onclick={() => (errorMsg = '')} class="text-rose-400 hover:text-rose-200">&times;</button>
    </div>
  {/if}

  <!-- Composer -->
  <div class="p-3 sm:p-4 border-t border-zinc-800/80 bg-zinc-950">
    <div class="max-w-3xl mx-auto flex items-end gap-2">
      <textarea
        bind:value={input}
        onkeydown={onKeyDown}
        rows="1"
        placeholder={llm?.running ? 'Tulis pesan... (Enter kirim, Shift+Enter baris baru)' : 'Load model dulu di tab Models...'}
        class="flex-1 resize-none rounded-xl bg-zinc-900 border border-zinc-800 focus:border-emerald-500/60 focus:outline-none px-3.5 py-2.5 text-sm text-zinc-100 placeholder:text-zinc-500 max-h-36"
      ></textarea>

      {#if streaming}
        <button
          onclick={stop}
          class="px-4 py-2.5 rounded-xl bg-rose-500/20 hover:bg-rose-500/30 text-rose-300 border border-rose-500/40 text-sm font-medium shrink-0 transition-colors"
        >
          Stop
        </button>
      {:else}
        <button
          onclick={send}
          disabled={!input.trim()}
          class="px-4 py-2.5 rounded-xl bg-emerald-500 hover:bg-emerald-400 disabled:opacity-40 disabled:hover:bg-emerald-500 text-zinc-950 font-medium text-sm shrink-0 transition-colors"
        >
          Send
        </button>
      {/if}
    </div>
  </div>
</div>
