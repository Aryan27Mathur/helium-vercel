export interface ParsedTranslations {
  [key: string]: {
    en?: string;
    es?: string;
    fr?: string;
    de?: string;
    ja?: string;
    zh?: string;
  };
}

export function extractComponentCode(text: string): string | null {
  const codeBlockRegex = /```(?:tsx?|jsx?|react)?\n([\s\S]*?)\n```/g;
  const matches = [...text.matchAll(codeBlockRegex)];

  if (matches.length === 0) return null;

  for (let i = matches.length - 1; i >= 0; i--) {
    const code = matches[i][1];
    if (
      code.includes('export default') ||
      code.includes('function') ||
      code.includes('const')
    ) {
      return code;
    }
  }
  return null;
}

export function extractTranslations(text: string): ParsedTranslations | null {
  const jsonBlockRegex = /```json\s*\n([\s\S]*?)\n```/g;
  const matches = [...text.matchAll(jsonBlockRegex)];

  for (const match of matches) {
    try {
      const parsed = JSON.parse(match[1].trim());
      if (typeof parsed !== 'object' || parsed === null) continue;

      const firstValue = Object.values(parsed)[0];
      if (typeof firstValue === 'object' && firstValue !== null && 'en' in (firstValue as Record<string, unknown>)) {
        return parsed as ParsedTranslations;
      }
    } catch {
      continue;
    }
  }

  return null;
}

export function extractTranslationKeys(code: string): string[] {
  const keyRegex = /\bt\(\s*['"`]([^'"`]+)['"`]/g;
  const keys = new Set<string>();
  let match;
  while ((match = keyRegex.exec(code)) !== null) {
    keys.add(match[1]);
  }
  return [...keys];
}

export function generateComponentName(firstUserMessage: string): string {
  const cleaned = firstUserMessage
    .replace(/^(create|build|make|design|generate)\s+(a|an|the|me)?\s*/i, '')
    .replace(/\s+(component|widget|element|ui)$/i, '')
    .trim();

  const words = cleaned.split(/\s+/).slice(0, 4);
  return words
    .map(w => w.charAt(0).toUpperCase() + w.slice(1).toLowerCase())
    .join(' ');
}
