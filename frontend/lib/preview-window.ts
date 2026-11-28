type PreviewPopup = { opener: unknown; closed: boolean; location: { replace(url: string): void }; close(): void };
type PreviewBrowser = { open(url: string, target: string): PreviewPopup | null };

/** Open synchronously for popup blockers; acquire a ticket reserved for this tab. */
export async function openPreviewTab(requestURL: () => Promise<string>, expectedOrigin: string, browser: PreviewBrowser = window) {
  const popup = browser.open("about:blank", "_blank");
  if (!popup) throw new Error("Allow popups to open the preview in a new tab.");
  popup.opener = null;
  try {
    const url = new URL(await requestURL());
    if (!["http:", "https:"].includes(url.protocol) || url.origin !== expectedOrigin || url.username || url.password)
      throw new Error("The preview returned an invalid address.");
    if (!popup.closed) popup.location.replace(url.toString());
  } catch (error) {
    popup.close();
    throw error;
  }
}
