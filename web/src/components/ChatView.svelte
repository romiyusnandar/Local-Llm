<script>
  import { api } from '../lib/api.js';
  import { renderMarkdown, splitThinking } from '../lib/markdown.js';

  let {
    conversation = $bindable(),
    llm,
    onSaved,
    onGoModels,
  } = $props();

  let input = $state('');
  let streaming = $state(false);
  let errorMsg = $state('');
  let showParams = $state(false);
  let copiedIdx = $state(-1);
  let editingIdx = $state(-1);
  let editText = $state('');
  let abortCtrl = null;
  let listEl = $state(null);
  let textareaEl = $state(null);

  // llama-server WebUI-style generation parameters (persisted locally)
  let genParams = $state(loadSavedParams());

  function loadSavedParams() {
    try {
      const raw = localStorage.getItem('local_ai_lite_gen_params');
      if (raw) return { systemPrompt: '', temperature: 0.7, top_p: 0.9, max_tokens: 0, ...JSON.parse(raw) };
    } catch {
      // ignore
    }
    return { systemPrompt: '', temperature: 0.7, top_p: 0.9, max_tokens: 0 };
  }

  $effect(() => {
    try {
      localStorage.setItem('local_ai_lite_gen_params', JSON.stringify(genParams));
    } catch {
      // ignore
    }
  });

  function scrollToBottom() {
    if (listEl) {
      requestAnimationFrame(() => {
        listEl.scrollTop = listEl.scrollHeight;
      });
    }
  }

  function autoResize() {
    if (!textareaEl) return;
    textareaEl.style.height = 'auto';
    textareaEl.style.height = Math.min(textareaEl.scrollHeight, 180) + 'px';
  }

  $effect(() => {
    conversation?.messages?.length;
    scrollToBottom();
  });

  async function runCompletion(historyMessages) {
    if (!llm?.running) {
      errorMsg = 'Belum ada model aktif. Buka tab Models untuk load model terlebih dahulu.';
      return;
    }

    errorMsg = '';
    const now = Date.now();
    const assistantMsg = {
      role: 'assistant',
      content: '',
      reasoning: '',
      stats: null,
      created_at: now,
    };

    conversation.messages = [...historyMessages, assistantMsg];
    conversation.model = llm.active_model || '';
    scrollToBottom();

    streaming = true;
    abortCtrl = new AbortController();

    const apiMessages = [];
    if (genParams.systemPrompt.trim()) {
      apiMessages.push({ role: 'system', content: genParams.systemPrompt.trim() });
    }
    for (const m of historyMessages) {
      apiMessages.push({ role: m.role, content: m.content });
    }

    try {
      await api.streamChat({
        messages: apiMessages,
        params: {
          temperature: genParams.temperature,
          top_p: genParams.top_p,
          max_tokens: genParams.max_tokens,
        },
        signal: abortCtrl.signal,
        onToken(chunk) {
          const lastIdx = conversation.messages.length - 1;
          conversation.messages[lastIdx].content += chunk;
          scrollToBottom();
        },
        onReasoning(chunk) {
          const lastIdx = conversation.messages.length - 1;
          conversation.messages[lastIdx].reasoning =
            (conversation.messages[lastIdx].reasoning || '') + chunk;
          scrollToBottom();
        },
        onStats(stats) {
          const lastIdx = conversation.messages.length - 1;
          conversation.messages[lastIdx].stats = stats;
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

  async function send() {
    const text = input.trim();
    if (!text || streaming) return;
    input = '';
    if (textareaEl) textareaEl.style.height = 'auto';
    const userMsg = { role: 'user', content: text, created_at: Date.now() };
    await runCompletion([...conversation.messages, userMsg]);
  }

  async function regenerate(assistantIndex) {
    if (streaming) return;
    const truncated = conversation.messages.slice(0, assistantIndex);
    if (truncated.length === 0) return;
    await runCompletion(truncated);
  }

  function startEdit(idx) {
    if (streaming) return;
    editingIdx = idx;
    editText = conversation.messages[idx].content;
  }

  async function saveEditAndResend(idx) {
    const text = editText.trim();
    if (!text || streaming) return;
    editingIdx = -1;
    const prefix = conversation.messages.slice(0, idx);
    const updatedUser = { role: 'user', content: text, created_at: Date.now() };
    await runCompletion([...prefix, updatedUser]);
  }

  async function copyMessage(idx, text) {
    try {
      await navigator.clipboard.writeText(text);
      copiedIdx = idx;
      setTimeout(() => {
        if (copiedIdx === idx) copiedIdx = -1;
      }, 1400);
    } catch {
      // ignore
    }
  }

  // Event delegation for Copy buttons inside rendered markdown code blocks
  function handleProseClick(e) {
    const btn = e.target.closest?.('[data-copy-code]');
    if (!btn) return;
    const codeEl = btn.closest('.code-wrap')?.querySelector('pre code');
    if (!codeEl) return;
    navigator.clipboard?.writeText(codeEl.textContent || '').then(() => {
      btn.textContent = 'Copied!';
      setTimeout(() => (btn.textContent = 'Copy'), 1300);
    });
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

  const starterPrompts = [
    'Jelaskan cara kerja kuantisasi GGUF Q4_K_M secara singkat',
    'Buatkan script bash untuk cek suhu & penggunaan RAM',
    'Bantu ringkas ide menjadi poin-poin terstruktur',
  ];
</script>

<div class="flex-1 flex flex-col min-h-0 relative">
  <!-- Collapsible Generation Parameters Drawer (llama-server style) -->
  {#if showParams}
    <div class="border-b border-zinc-800/90 bg-zinc-900/95 backdrop-blur px-4 py-3.5 shrink-0">
      <div class="max-w-3xl mx-auto space-y-3">
        <div class="flex items-center justify-between">
          <span class="text-xs font-semibold text-zinc-200">Generation Parameters</span>
          <button
            onclick={() => (showParams = false)}
            class="text-xs text-zinc-400 hover:text-zinc-100"
          >
            Done
          </button>
        </div>

        <label class="block space-y-1 text-xs">
          <span class="text-zinc-400">System Prompt</span>
          <textarea
            bind:value={genParams.systemPrompt}
            rows="2"
            placeholder="Optional system instruction (e.g. You are a concise assistant...)"
            class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-3 py-2 text-xs text-zinc-100 focus:outline-none focus:border-zinc-600"
          ></textarea>
        </label>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
          <label class="space-y-1">
            <div class="flex justify-between text-zinc-400">
              <span>Temperature</span>
              <span class="font-mono text-zinc-200">{genParams.temperature}</span>
            </div>
            <input
              type="range"
              min="0"
              max="1.5"
              step="0.05"
              bind:value={genParams.temperature}
              class="w-full accent-zinc-200"
            />
          </label>

          <label class="space-y-1">
            <div class="flex justify-between text-zinc-400">
              <span>Top-P</span>
              <span class="font-mono text-zinc-200">{genParams.top_p}</span>
            </div>
            <input
              type="range"
              min="0.1"
              max="1"
              step="0.05"
              bind:value={genParams.top_p}
              class="w-full accent-zinc-200"
            />
          </label>

          <label class="space-y-1">
            <span class="text-zinc-400 block">Max Tokens (0 = unlimited)</span>
            <input
              type="number"
              min="0"
              max="32768"
              step="64"
              bind:value={genParams.max_tokens}
              class="w-full rounded-lg bg-zinc-950 border border-zinc-800 px-2.5 py-1 text-xs font-mono text-zinc-100"
            />
          </label>
        </div>
      </div>
    </div>
  {/if}

  <!-- Messages Scroll Area -->
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    bind:this={listEl}
    onclick={handleProseClick}
    class="flex-1 overflow-y-auto px-3 sm:px-6 pt-5 pb-6"
  >
    {#if conversation.messages.length === 0}
      <div class="h-full flex flex-col items-center justify-center text-center max-w-xl mx-auto py-10">
        <div class="w-10 h-10 rounded-full bg-zinc-900 border border-zinc-800 flex items-center justify-center text-zinc-200 font-semibold text-sm mb-4">
          AI
        </div>
        <h2 class="text-xl font-semibold tracking-tight text-zinc-100">
          {#if llm?.running}
            {llm.active_model}
          {:else}
            How can I help you today?
          {/if}
        </h2>
        <p class="text-xs text-zinc-500 mt-1.5">
          100% local inference &middot; ultra-lightweight web UI
        </p>

        {#if !llm?.running}
          <button
            onclick={onGoModels}
            class="mt-5 px-4 py-2 rounded-full bg-zinc-100 hover:bg-white text-zinc-950 font-medium text-xs transition-colors"
          >
            Load / Download Model
          </button>
        {:else}
          <div class="mt-6 flex flex-wrap justify-center gap-2">
            {#each starterPrompts as prompt}
              <button
                onclick={() => {
                  input = prompt;
                  send();
                }}
                class="text-left text-xs px-3.5 py-2 rounded-xl bg-zinc-900/70 hover:bg-zinc-800/80 border border-zinc-800/90 text-zinc-300 transition-colors"
              >
                {prompt}
              </button>
            {/each}
          </div>
        {/if}
      </div>
    {:else}
      <div class="max-w-3xl mx-auto space-y-6">
        {#each conversation.messages as msg, i (i)}
          {#if msg.role === 'user'}
            <!-- User message: clean rounded pill on the right -->
            <div class="group flex flex-col items-end gap-1">
              {#if editingIdx === i}
                <div class="w-full max-w-xl rounded-2xl bg-zinc-900 border border-zinc-700 p-3 space-y-2.5">
                  <textarea
                    bind:value={editText}
                    rows="3"
                    class="w-full bg-transparent text-sm text-zinc-100 focus:outline-none resize-none"
                  ></textarea>
                  <div class="flex justify-end gap-2">
                    <button
                      onclick={() => (editingIdx = -1)}
                      class="px-3 py-1 rounded-lg bg-zinc-800 text-zinc-300 text-xs hover:bg-zinc-700"
                    >
                      Cancel
                    </button>
                    <button
                      onclick={() => saveEditAndResend(i)}
                      class="px-3 py-1 rounded-lg bg-zinc-100 text-zinc-950 font-medium text-xs hover:bg-white"
                    >
                      Save &amp; Send
                    </button>
                  </div>
                </div>
              {:else}
                <div class="max-w-[85%] sm:max-w-[78%] rounded-3xl rounded-br-md bg-zinc-800/90 px-4 py-2.5 text-[0.94rem] leading-relaxed text-zinc-100">
                  <p class="whitespace-pre-wrap break-words">{msg.content}</p>
                </div>
                <div class="flex items-center gap-2 px-1 opacity-0 group-hover:opacity-100 transition-opacity text-[11px] text-zinc-500">
                  <button onclick={() => copyMessage(i, msg.content)} class="hover:text-zinc-200">
                    {copiedIdx === i ? 'Copied' : 'Copy'}
                  </button>
                  {#if !streaming}
                    <button onclick={() => startEdit(i)} class="hover:text-zinc-200">Edit</button>
                  {/if}
                </div>
              {/if}
            </div>
          {:else}
            <!-- Assistant message: full-width clean prose (llama-server WebUI style) -->
            {@const parsed = splitThinking(msg.content, msg.reasoning)}
            {@const isLastStreaming = streaming && i === conversation.messages.length - 1}
            <div class="group space-y-2">
              <!-- Collapsible Thinking / Reasoning block -->
              {#if parsed.thinking}
                <details
                  open={parsed.isThinkingOpen || (isLastStreaming && !parsed.answer)}
                  class="rounded-xl bg-zinc-900/70 border border-zinc-800/80 text-xs text-zinc-400"
                >
                  <summary class="cursor-pointer select-none px-3.5 py-2 font-medium text-zinc-300 flex items-center gap-2">
                    {#if isLastStreaming && !parsed.answer}
                      <span class="w-1.5 h-1.5 rounded-full bg-amber-400 animate-pulse"></span>
                      <span>Thinking...</span>
                    {:else}
                      <span class="text-zinc-500">&#9656;</span>
                      <span>Thought process</span>
                    {/if}
                  </summary>
                  <div class="px-3.5 pb-3 pt-1 border-t border-zinc-800/60 whitespace-pre-wrap font-mono text-[11px] leading-relaxed text-zinc-400">
                    {parsed.thinking}
                  </div>
                </details>
              {/if}

              <!-- Main response prose -->
              {#if parsed.answer}
                <div class="md-body break-words">{@html renderMarkdown(parsed.answer)}</div>
              {:else if isLastStreaming && !parsed.thinking}
                <div class="flex items-center gap-1.5 py-1 text-zinc-500 text-xs">
                  <span class="w-1.5 h-1.5 rounded-full bg-zinc-400 animate-bounce"></span>
                  <span class="w-1.5 h-1.5 rounded-full bg-zinc-400 animate-bounce [animation-delay:120ms]"></span>
                  <span class="w-1.5 h-1.5 rounded-full bg-zinc-400 animate-bounce [animation-delay:240ms]"></span>
                </div>
              {/if}

              <!-- Action bar + tok/s telemetry -->
              {#if !isLastStreaming || msg.stats}
                <div class="flex flex-wrap items-center gap-3 pt-0.5 text-[11px] text-zinc-500">
                  {#if !isLastStreaming}
                    <button
                      onclick={() => copyMessage(i, parsed.answer || msg.content)}
                      class="hover:text-zinc-200 transition-colors"
                    >
                      {copiedIdx === i ? 'Copied' : 'Copy'}
                    </button>
                    <button
                      onclick={() => regenerate(i)}
                      disabled={streaming}
                      class="hover:text-zinc-200 disabled:opacity-40 transition-colors"
                    >
                      Regenerate
                    </button>
                  {/if}
                  {#if msg.stats}
                    <span class="font-mono text-zinc-500">
                      {msg.stats.tps} t/s &middot; {msg.stats.tokens} tokens
                    </span>
                  {/if}
                </div>
              {/if}
            </div>
          {/if}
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

  <!-- Floating Rounded Composer (llama.cpp WebUI / ChatGPT style) -->
  <div class="px-3 sm:px-6 pb-3 sm:pb-4 pt-1 bg-zinc-950 shrink-0">
    <div class="max-w-3xl mx-auto">
      <div class="rounded-2xl bg-zinc-900 border border-zinc-800 focus-within:border-zinc-600 transition-colors px-3 py-2 flex flex-col gap-1.5 shadow-lg shadow-black/30">
        <textarea
          bind:this={textareaEl}
          bind:value={input}
          oninput={autoResize}
          onkeydown={onKeyDown}
          rows="1"
          placeholder={llm?.running ? 'Type a message...' : 'Load a model in Models tab to start chatting...'}
          class="w-full resize-none bg-transparent px-1 py-1 text-sm text-zinc-100 placeholder:text-zinc-500 focus:outline-none max-h-44"
        ></textarea>

        <div class="flex items-center justify-between gap-2 pt-0.5">
          <button
            onclick={() => (showParams = !showParams)}
            class="text-[11px] font-mono px-2.5 py-1 rounded-lg border transition-colors {showParams
              ? 'bg-zinc-800 border-zinc-700 text-zinc-100'
              : 'bg-transparent border-transparent text-zinc-500 hover:text-zinc-300 hover:bg-zinc-800/60'}"
            title="Generation parameters (Temperature, Top-P, System Prompt)"
          >
            Temp {genParams.temperature}{genParams.systemPrompt.trim() ? ' · Sys' : ''}
          </button>

          {#if streaming}
            <button
              onclick={stop}
              class="w-8 h-8 rounded-full bg-zinc-100 hover:bg-white text-zinc-950 flex items-center justify-center transition-colors shrink-0"
              title="Stop generating"
              aria-label="Stop generating"
            >
              <span class="w-2.5 h-2.5 rounded-[2px] bg-zinc-950"></span>
            </button>
          {:else}
            <button
              onclick={send}
              disabled={!input.trim()}
              class="w-8 h-8 rounded-full bg-zinc-100 hover:bg-white disabled:bg-zinc-800 disabled:text-zinc-600 text-zinc-950 flex items-center justify-center transition-colors shrink-0"
              title="Send (Enter)"
              aria-label="Send message"
            >
              <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M5 12h14M12 5l7 7-7 7" />
              </svg>
            </button>
          {/if}
        </div>
      </div>
    </div>
  </div>
</div>
