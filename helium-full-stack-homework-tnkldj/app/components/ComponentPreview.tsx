'use client';

import { useState, useEffect, useMemo, useCallback } from 'react';
import { SandpackProvider, SandpackPreview } from '@codesandbox/sandpack-react';
import LocaleSelector from './LocaleSelector';
import { LocalizationDB } from '../lib/database';

interface ComponentPreviewProps {
  componentCode: string;
}

export default function ComponentPreview({ componentCode }: ComponentPreviewProps) {
  const [processedCode, setProcessedCode] = useState<string>('');
  const [currentLocale, setCurrentLocale] = useState<string>('en');
  const [translations, setTranslations] = useState<Record<string, string>>({});
  const db = LocalizationDB.getInstance();

  const loadTranslations = useCallback(async (locale: string) => {
    try {
      const t = await db.getTranslations(locale);
      setTranslations(t);
    } catch {
      setTranslations({});
    }
  }, [db]);

  useEffect(() => {
    loadTranslations(currentLocale);
  }, [currentLocale, loadTranslations]);

  function refreshTranslations() {
    loadTranslations(currentLocale);
  }

  useEffect(() => {
    if (!componentCode.trim()) {
      setProcessedCode('');
      return;
    }

    let code = componentCode.trim();

    if (code) {
      if (!code.includes('import React') && !code.includes('import * as React')) {
        code = `import React from 'react';\n${code}`;
      }

      const needsHooks = [];
      if (code.includes('useState') && !code.includes('{ useState')) {
        needsHooks.push('useState');
      }
      if (code.includes('useEffect') && !code.includes('{ useEffect')) {
        needsHooks.push('useEffect');
      }

      if (needsHooks.length > 0) {
        code = code.replace(
          'import React from \'react\';',
          `import React, { ${needsHooks.join(', ')} } from 'react';`
        );
      }
    }

    setProcessedCode(code);
  }, [componentCode]);

  const displayCode = processedCode || `import React from 'react';

export default function EmptyState() {
  return (
    <div style={{
      padding: '40px',
      textAlign: 'center',
      color: '#666',
      fontFamily: 'system-ui, sans-serif'
    }}>
      <div style={{
        width: '64px',
        height: '64px',
        margin: '0 auto 16px',
        backgroundColor: '#f3f4f6',
        borderRadius: '8px',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center'
      }}>
        <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
          <polyline points="16,18 22,12 16,6"></polyline>
          <polyline points="8,6 2,12 8,18"></polyline>
        </svg>
      </div>
      <h3 style={{ margin: '0 0 8px', fontSize: '18px', fontWeight: '600' }}>
        Preview Ready
      </h3>
      <p style={{ margin: '0', fontSize: '14px' }}>
        Your component will appear here when generated
      </p>
    </div>
  );
}`;

  const translationsModule = useMemo(() => {
    const escaped = JSON.stringify(translations);
    return `const translations = ${escaped};
export function t(key, fallback) {
  return translations[key] || fallback || key;
}
export default t;`;
  }, [translations]);

  const appCode = `import React from 'react';
import Component from './Component';

export default function App() {
  const demoProps = {
    items: [
      { label: 'Home', href: '#home' },
      { label: 'About', href: '#about' },
      { label: 'Services', href: '#services' },
      { label: 'Contact', href: '#contact' }
    ],
    children: 'Click me',
    onClick: () => console.log('Button clicked!'),
    title: 'Demo Title',
    description: 'This is a demo description.',
    placeholder: 'Enter text here...',
    text: 'Demo text',
    name: 'Demo Name',
    value: 'Demo Value'
  };

  try {
    return (
      <div style={{ padding: '20px', fontFamily: 'system-ui, sans-serif' }}>
        <Component {...demoProps} />
      </div>
    );
  } catch (error) {
    return (
      <div style={{ padding: '20px', color: 'red' }}>
        <h3>Component Error</h3>
        <pre>{error.toString()}</pre>
      </div>
    );
  }
}`;

  const sandpackKey = `${displayCode.length}:${translationsModule}`;

  return (
    <div className="h-full flex flex-col">
      <div className="border-b border-gray-200 dark:border-gray-700 p-4 flex-shrink-0">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold text-gray-900 dark:text-white">Live Preview</h2>
          <div className="flex items-center gap-2">
            <button
              onClick={refreshTranslations}
              className="p-2 text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200 transition-colors rounded-lg hover:bg-gray-100 dark:hover:bg-gray-800"
              title="Refresh translations"
            >
              <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
              </svg>
            </button>
            <LocaleSelector
              currentLocale={currentLocale}
              onLocaleChange={setCurrentLocale}
            />
          </div>
        </div>
      </div>

      <div className="flex-1 min-h-0" style={{ height: '100%', width: '100%' }}>
        <SandpackProvider
          key={sandpackKey}
          template="react"
          theme="light"
          files={{
            '/App.js': appCode,
            '/Component.js': displayCode,
            '/translations.js': translationsModule,
            '/styles.css': `
              @tailwind base;
              @tailwind components;
              @tailwind utilities;
            `,
            'postcss.config.js': `
              module.exports = {
                plugins: {
                  tailwindcss: {},
                  autoprefixer: {},
                },
              }
            `,
            'tailwind.config.js': `
              module.exports = {
                content: [
                  './pages/**/*.{js,ts,jsx,tsx}',
                  './components/**/*.{js,ts,jsx,tsx}',
                ],
                theme: {
                  extend: {},
                },
                plugins: [],
              }
            `,
          }}
          style={{
            height: '100%',
            width: '100%',
            border: 'none',
            borderRadius: '0'
          }}
          options={{
            autorun: true,
            externalResources: ['https://cdn.tailwindcss.com'],
          }}
        >
          <SandpackPreview
            style={{
              height: '100%',
              width: '100%',
              border: 'none',
              borderRadius: '0'
            }}
            showOpenInCodeSandbox={false}
            showRefreshButton={true}
            actionsChildren={null}
          />
        </SandpackProvider>
      </div>
    </div>
  );
}
