// Browsers offer the clipboard API only on HTTPS and localhost, so a server opened
// by its LAN address needs the older command.
export async function copyText(text: string): Promise<boolean> {
    try {
        await navigator.clipboard.writeText(text);
        return true;
    } catch {
        const focused = document.activeElement;
        const area = document.createElement("textarea");
        area.value = text;
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.append(area);
        area.select();
        const copied = document.execCommand("copy");
        area.remove();
        if (focused instanceof HTMLElement) focused.focus();
        return copied;
    }
}
