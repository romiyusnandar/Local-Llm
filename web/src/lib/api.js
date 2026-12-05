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

  async streamChat({ messages, signal, onToken }) {
    const res = await fetch('/api/chat/completions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        messages: messages.map((m) => ({ role: m.role, content: m.content })),
        stream: true,
      }),
      signal,
    });

    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || `HTTP ${res.status}`);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      const lines = buffer.split('\n');
      buffer = lines.pop() || '';

      for (const rawLine of lines) {
        const line = rawLine.trim();
        if (!line.startsWith('data:')) continue;
        const payload = line.slice(5).trim();
        if (!payload || payload === '[DONE]') continue;
        try {
          const parsed = JSON.parse(payload);
          const delta = parsed.choices?.[0]?.delta?.content;
          if (delta) onToken(delta);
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
