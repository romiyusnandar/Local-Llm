async function request(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

export const api = {
  getSystemStats: () => request('/api/system/stats'),
  getSettings: () => request('/api/settings'),
  updateSettings: (settings) =>
    request('/api/settings', { method: 'PUT', body: JSON.stringify(settings) }),

  getModels: () => request('/api/models'),
  startDownload: (url, filename = '') =>
    request('/api/models/download', {
      method: 'POST',
      body: JSON.stringify({ url, filename }),
    }),
  getDownloadProgress: () => request('/api/models/download/progress'),
  cancelDownload: () => request('/api/models/download/cancel', { method: 'POST' }),
  deleteModel: (filename) =>
    request(`/api/models/${encodeURIComponent(filename)}`, { method: 'DELETE' }),

  loadLLM: (filename) =>
    request('/api/engines/llm/load', {
      method: 'POST',
      body: JSON.stringify({ filename }),
    }),
  unloadLLM: () => request('/api/engines/llm/unload', { method: 'POST' }),

  installBackend: () => request('/api/backend/install', { method: 'POST' }),
  cancelBackendInstall: () => request('/api/backend/cancel', { method: 'POST' }),

  listChats: () => request('/api/chats'),
  getChat: (id) => request(`/api/chats/${encodeURIComponent(id)}`),
  saveChat: (conv) =>
    request('/api/chats', { method: 'POST', body: JSON.stringify(conv) }),
  deleteChat: (id) =>
    request(`/api/chats/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  async streamChat({ messages, params = {}, signal, onToken, onReasoning, onStats }) {
    const payload = {
      messages: messages.map((m) => ({ role: m.role, content: m.content })),
      stream: true,
    };
    if (params.temperature !== undefined) payload.temperature = Number(params.temperature);
    if (params.top_p !== undefined) payload.top_p = Number(params.top_p);
    if (params.max_tokens && Number(params.max_tokens) > 0) {
      payload.max_tokens = Number(params.max_tokens);
    }

    const res = await fetch('/api/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      signal,
    });

    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || `HTTP ${res.status}`);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let tokenCount = 0;
    let firstTokenAt = 0;
    let serverTimings = null;

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      const lines = buffer.split('\n');
      buffer = lines.pop() || '';

      for (const rawLine of lines) {
        const line = rawLine.trim();
        if (!line.startsWith('data:')) continue;
        const dataStr = line.slice(5).trim();
        if (!dataStr || dataStr === '[DONE]') continue;
        try {
          const parsed = JSON.parse(dataStr);
          const delta = parsed.choices?.[0]?.delta;
          if (delta?.reasoning_content) {
            if (!firstTokenAt) firstTokenAt = performance.now();
            tokenCount++;
            onReasoning?.(delta.reasoning_content);
          }
          if (delta?.content) {
            if (!firstTokenAt) firstTokenAt = performance.now();
            tokenCount++;
            onToken?.(delta.content);
          }
          if (parsed.timings) {
            serverTimings = parsed.timings;
          }
          if (firstTokenAt && tokenCount > 0) {
            const elapsedSec = Math.max((performance.now() - firstTokenAt) / 1000, 0.05);
            const tps = serverTimings?.predicted_per_second
              ? serverTimings.predicted_per_second
              : tokenCount / elapsedSec;
            const totalTokens = serverTimings?.predicted_n || tokenCount;
            onStats?.({ tokens: totalTokens, tps: Number(tps.toFixed(1)) });
          }
        } catch {
          // ignore partial/non-JSON SSE frames
        }
      }
    }
  },
};

export function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / Math.pow(1024, i)).toFixed(i >= 2 ? 2 : 0)} ${units[i]}`;
}
