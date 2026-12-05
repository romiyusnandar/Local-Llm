// Ultra-lightweight, XSS-safe Markdown + <think> parser (~2.5 KB) with copyable code blocks.

function escapeHTML(str) {
  return str
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function renderInline(text) {
  let out = escapeHTML(text);
  out = out.replace(/`([^`]+)`/g, '<code>$1</code>');
  out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  out = out.replace(/\*([^*]+)\*/g, '<em>$1</em>');
  out = out.replace(
    /\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
    '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>'
  );
  return out;
}

/**
 * Extracts <think>...</think> (including unclosed streaming <think> blocks)
 * or combines with llama-server's separate reasoning_content field.
 */
export function splitThinking(content = '', reasoning = '') {
  let think = reasoning || '';
  let answer = content || '';

  const fullMatch = answer.match(/<think>([\s\S]*?)<\/think>/);
  if (fullMatch) {
    think = (think ? think + '\n' : '') + fullMatch[1].trim();
    answer = answer.replace(/<think>[\s\S]*?<\/think>/, '').trimStart();
    return { thinking: think, answer, isThinkingOpen: false };
  }

  const openIdx = answer.indexOf('<think>');
  if (openIdx !== -1) {
    think = (think ? think + '\n' : '') + answer.slice(openIdx + 7);
    answer = answer.slice(0, openIdx).trim();
    return { thinking: think, answer, isThinkingOpen: true };
  }

  return { thinking: think, answer, isThinkingOpen: false };
}

export function renderMarkdown(src = '') {
  if (!src) return '';

  // Extract fenced code blocks with llama.cpp-style header bar + copy button
  const codeBlocks = [];
  const placeholderText = src.replace(/```([\w-]*)\n?([\s\S]*?)```/g, (_, lang, code) => {
    const idx = codeBlocks.length;
    const cleanCode = code.replace(/\n$/, '');
    const langLabel = lang ? escapeHTML(lang) : 'text';
    codeBlocks.push(
      `<div class="code-wrap"><div class="code-hdr"><span>${langLabel}</span><button type="button" class="code-copy-btn" data-copy-code="1">Copy</button></div><pre><code>${escapeHTML(cleanCode)}</code></pre></div>`
    );
    return `\u0000CODEBLOCK_${idx}\u0000`;
  });

  const lines = placeholderText.split('\n');
  const html = [];
  let inList = null;

  const closeList = () => {
    if (inList) {
      html.push(`</${inList}>`);
      inList = null;
    }
  };

  for (const line of lines) {
    const trimmed = line.trim();

    if (/^\u0000CODEBLOCK_\d+\u0000$/.test(trimmed)) {
      closeList();
      html.push(trimmed);
      continue;
    }

    if (!trimmed) {
      closeList();
      continue;
    }

    if (/^---+$/.test(trimmed)) {
      closeList();
      html.push('<hr />');
      continue;
    }

    const heading = trimmed.match(/^(#{1,3})\s+(.*)$/);
    if (heading) {
      closeList();
      const lvl = heading[1].length;
      html.push(`<h${lvl}>${renderInline(heading[2])}</h${lvl}>`);
      continue;
    }

    if (trimmed.startsWith('> ')) {
      closeList();
      html.push(`<blockquote>${renderInline(trimmed.slice(2))}</blockquote>`);
      continue;
    }

    const ulMatch = trimmed.match(/^[-*]\s+(.*)$/);
    if (ulMatch) {
      if (inList !== 'ul') {
        closeList();
        inList = 'ul';
        html.push('<ul>');
      }
      html.push(`<li>${renderInline(ulMatch[1])}</li>`);
      continue;
    }

    const olMatch = trimmed.match(/^\d+\.\s+(.*)$/);
    if (olMatch) {
      if (inList !== 'ol') {
        closeList();
        inList = 'ol';
        html.push('<ol>');
      }
      html.push(`<li>${renderInline(olMatch[1])}</li>`);
      continue;
    }

    closeList();
    html.push(`<p>${renderInline(trimmed)}</p>`);
  }
  closeList();

  return html.join('\n').replace(/\u0000CODEBLOCK_(\d+)\u0000/g, (_, idx) => codeBlocks[Number(idx)]);
}
