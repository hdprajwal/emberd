import { RootProvider } from 'fumadocs-ui/provider/next';
import type { Metadata } from 'next';
import './global.css';
import { Inter, JetBrains_Mono, Schibsted_Grotesk } from 'next/font/google';

const description =
  'Run untrusted agent code in Firecracker microVMs on your own Linux machine. Create a sandbox, run code, delete it, over a small HTTP API.';

export const metadata: Metadata = {
  metadataBase: new URL('https://emberd.hdprajwal.dev'),
  title: {
    default: 'emberd: microVM sandboxes for agent code',
    template: '%s | emberd',
  },
  description,
};

const inter = Inter({
  subsets: ['latin'],
});

// Shared by the landing and the docs: Schibsted Grotesk for the landing and
// docs headings, JetBrains Mono for code. Consumed in global.css.
const display = Schibsted_Grotesk({
  subsets: ['latin'],
  variable: '--font-paper-display',
  display: 'swap',
});

const mono = JetBrains_Mono({
  subsets: ['latin'],
  variable: '--font-paper-mono',
  display: 'swap',
});

export default function Layout({ children }: LayoutProps<'/'>) {
  return (
    <html
      lang="en"
      className={`${inter.className} ${display.variable} ${mono.variable}`}
      suppressHydrationWarning
    >
      <body className="flex flex-col min-h-screen">
        <RootProvider theme={{ defaultTheme: 'system' }}>{children}</RootProvider>
      </body>
    </html>
  );
}
