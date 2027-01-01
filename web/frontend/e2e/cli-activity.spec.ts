import { expect, test, type Locator, type Page } from "@playwright/test";
import { fixtureToken } from "./fixtures/recording-review";
import serverDefaults from "./fixtures/server-defaults.json" with { type: "json" };

// Rows show the time of the latest request.
test.use({ timezoneId: "UTC" });

const recording = (id: string, title: string, devices: string[] = []) => ({
    id,
    title,
    status: "completed",
    created_at: "2026-11-14T17:00:00Z",
    audio_path: `/uploads/${id}.m4a`,
    cli_activity: devices.map((device, index) => ({ device, address: `192.0.2.${index + 1}`, first_request_at: "2026-11-14T17:00:00Z", last_request_at: "2026-12-01T09:30:00Z" })),
});

async function openRecordings(page: Page, path: string, recordings: ReturnType<typeof recording>[], active: { recording_id: string }[] = []) {
    const deleted: string[] = [];
    await page.addInitScript((token) => {
        localStorage.setItem("auth-storage", JSON.stringify({ state: { token }, version: 0 }));
    }, fixtureToken);
    await page.route("**/health", (route) => route.fulfill({ json: { status: "healthy" } }));
    await page.route("**/api/**", async (route) => {
        const url = new URL(route.request().url());
        if (route.request().method() === "DELETE") {
            const id = url.pathname.split("/").at(-1)!;
            deleted.push(id);
            recordings.splice(recordings.findIndex((entry) => entry.id === id), 1);
            return route.fulfill({ json: {} });
        }
        if (url.pathname === "/api/v1/admin/queue/activity") return route.fulfill({ json: { recordings: active } });
        const opened = recordings.find(({ id }) => url.pathname === `/api/v1/transcription/${id}`);
        if (opened) return route.fulfill({ json: opened });
        if (url.pathname !== "/api/v1/transcription/list") return route.fulfill({ status: 404, json: {} });
        const source = url.searchParams.get("source");
        const jobs = recordings.filter(({ title, cli_activity }) =>
            (!source || source === (cli_activity.length ? "cli" : "web")) && title.includes(url.searchParams.get("q") ?? ""));
        const pagination = { page: 1, limit: 20, total: jobs.length, pages: 1 };
        if (url.searchParams.get("limit") === "0") return route.fulfill({ json: { jobs: [], pagination } });
        expect(url.searchParams.get("sort_by")).toBe(source === "cli" ? "cli_activity" : "created_at");
        return route.fulfill({ json: { jobs, pagination } });
    });
    await page.goto(path);
    return deleted;
}

// Its buttons are transcribe, advanced transcribe, delete and clear.
const selectionBar = (page: Page) => page.getByText("Selected", { exact: true }).locator("xpath=../..");

// Small screens shorten "All recordings" to "All".
const expectCounts = async (page: Page, all: number, web: number, cli: number) => {
    await expect(page.getByRole("tab", { name: new RegExp(`^All( recordings)? ${all}$`) })).toBeVisible();
    await expect(page.getByRole("tab", { name: `Web ${web}`, exact: true })).toBeVisible();
    await expect(page.getByRole("tab", { name: `CLI ${cli}`, exact: true })).toBeVisible();
};

test("Web and CLI split the recordings between them", async ({ page }) => {
    await openRecordings(page, "/", [
        recording("web", "Board meeting"),
        recording("agent", "Site visit", ["offsite-agent", "laptop"]),
        recording("older", "Interview", [""]),
    ]);
    const list = page.getByRole("tabpanel");
    await expect(page.getByRole("tab", { name: "Web" })).toHaveAttribute("aria-selected", "true");
    await expect(list.getByRole("heading")).toHaveText(["Board meeting"]);
    await expect(page.getByRole("tab")).toHaveText([/^Web/, /^CLI/, /^All/]);
    await expectCounts(page, 3, 1, 2);

    await page.getByRole("tab", { name: "All" }).click();
    await expect(list.getByRole("heading")).toHaveText(["Board meeting", "Site visit", "Interview"]);
    await expect(list.getByText("CLI · offsite-agent, laptop")).toBeVisible();

    await page.getByRole("tab", { name: "CLI" }).click();
    await expect(list.getByRole("heading")).toHaveText(["Site visit", "Interview"]);
    await expect(list.getByText("offsite-agent (192.0.2.1), laptop (192.0.2.2)", { exact: true })).toBeVisible();
    // Small screens keep the name alone, but a nameless device always shows its address.
    await expect(list.getByText("(192.0.2.2)", { exact: true })).toBeVisible({ visible: page.viewportSize()!.width >= 640 });
    await expect(list.getByText("192.0.2.1", { exact: true })).toBeVisible();
    await expect(list.getByText(/^Dec 1, .*\d:30/)).toHaveCount(2);

    await page.reload();
    await expect(page.getByRole("tab", { name: "CLI" })).toHaveAttribute("aria-selected", "true");
    await expect(list.getByRole("heading")).toHaveText(["Site visit", "Interview"]);
    await expectCounts(page, 3, 1, 2);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
});

test("a search shows which tab has the match", async ({ page }) => {
    await openRecordings(page, "/", [recording("web", "Board meeting"), recording("agent", "Site visit", ["laptop"])]);
    await page.getByPlaceholder("Search web recordings...").fill("Site");
    await expect(page.getByText("No web recordings match your search.")).toBeVisible();
    await expectCounts(page, 1, 0, 1);
    await page.getByRole("tab", { name: "CLI" }).click();
    await expect(page.getByRole("tabpanel").getByRole("heading")).toHaveText(["Site visit"]);
});

test("an open page shows what the CLI starts elsewhere", async ({ page }) => {
    const recordings = [recording("older", "Interview", ["laptop"])];
    const active: { recording_id: string }[] = [];
    await page.clock.install();
    await openRecordings(page, "/?view=cli", recordings, active);
    const list = page.getByRole("tabpanel");
    await expect(list.getByRole("heading")).toHaveText(["Interview"]);

    recordings.unshift(recording("agent", "Site visit", ["offsite-agent"]));
    active.push({ recording_id: "agent" });
    await page.clock.fastForward(6000);
    await expect(list.getByRole("heading")).toHaveText(["Site visit", "Interview"]);
    await expectCounts(page, 2, 0, 2);

    // An upload that is not transcribed never shows up as activity.
    recordings.unshift(recording("upload", "Voice memo", ["offsite-agent"]));
    await page.clock.fastForward(6000);
    await expect(list.getByRole("heading")).toHaveText(["Voice memo", "Site visit", "Interview"]);
    await expectCounts(page, 3, 0, 3);
});

test("a selected recording is let go once the CLI or a search takes it out of sight", async ({ page }) => {
    const recordings = [recording("moved", "Board meeting"), recording("kept", "Budget")];
    const active: { recording_id: string }[] = [];
    await page.clock.install();
    await openRecordings(page, "/", recordings, active);
    const selected = page.getByText("Selected", { exact: true });
    await page.getByRole("heading", { name: "Board meeting" }).click({ modifiers: ["Shift"] });
    await selectionBar(page).getByRole("button").nth(2).click();
    const confirmation = page.getByRole("alertdialog");
    await expect(confirmation).toBeVisible();
    recordings[0] = recording("moved", "Board meeting", ["laptop"]);
    active.push({ recording_id: "moved" });
    await page.clock.fastForward(6000);
    await expect(confirmation).toBeHidden();
    await expect(page.getByRole("tabpanel").getByRole("heading")).toHaveText(["Budget"]);
    await expect(selected).toBeHidden();

    await page.getByRole("heading", { name: "Budget" }).click({ modifiers: ["Shift"] });
    await expect(selected).toBeVisible();
    await page.getByPlaceholder("Search web recordings...").fill("Board");
    await expect(page.getByText("No web recordings match your search.")).toBeVisible();
    await expect(selected).toBeHidden();
});

test("a row's own button transcribes that row, and the selection bar the selected ones", async ({ page }) => {
    test.skip(page.viewportSize()!.width < 768, "rows have no buttons on small screens");
    await openRecordings(page, "/", [recording("clicked", "Board meeting"), recording("selected", "Budget")]);
    await page.route("**/api/v1/profiles", (route) => route.fulfill({ json: [serverDefaults.profile] }));
    const started: string[] = [];
    await page.route("**/api/v1/transcription/*/start", (route) => {
        started.push(new URL(route.request().url()).pathname.split("/").at(-2)!);
        return route.fulfill({ json: {} });
    });
    const open = async (button: Locator, choice: string) => {
        await button.click();
        await page.getByRole("dialog").getByRole("button", { name: choice }).click();
        await expect(page.getByRole("dialog")).toBeHidden();
    };

    await page.getByRole("heading", { name: "Budget" }).click({ modifiers: ["Shift"] });
    const row = page.getByRole("heading", { name: "Board meeting" }).locator("xpath=ancestor::*[contains(@class, 'group')][1]");
    await row.hover();
    await open(row.getByRole("button").first(), "Start Transcription");
    await expect.poll(() => started).toEqual(["clicked"]);
    await row.hover();
    await open(row.getByRole("button").first(), "Cancel");
    await open(selectionBar(page).getByRole("button").first(), "Start Transcription");
    await expect.poll(() => started).toEqual(["clicked", "selected"]);
});

test("a tab that cannot be loaded says so instead of looking empty", async ({ page }) => {
    await page.clock.install();
    await openRecordings(page, "/", [recording("agent", "Site visit", ["laptop"])]);
    await expectCounts(page, 1, 0, 1);
    await page.route("**/api/v1/transcription/list?**", (route) => route.fulfill({ status: 500, json: {} }));
    await page.getByRole("tab", { name: "CLI" }).click();
    await expect(async () => {
        await page.clock.fastForward(5000); // The page tries a few times first.
        await expect(page.getByRole("heading", { name: "Could not load your recordings" })).toBeVisible({ timeout: 500 });
    }).toPass();
    await page.unroute("**/api/v1/transcription/list?**");
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("tabpanel").getByRole("heading")).toHaveText(["Site visit"]);
});

test("adding a file from the CLI tab opens the Web tab, where it goes", async ({ page }) => {
    await openRecordings(page, "/?view=cli", []);
    await expect(page.getByRole("tab", { name: "CLI" })).toHaveAttribute("aria-selected", "true");
    await page.locator('input[type="file"]').first().setInputFiles({ name: "memo.mp3", mimeType: "audio/mpeg", buffer: Buffer.from("audio") });
    await expect(page.getByRole("tab", { name: "Web" })).toHaveAttribute("aria-selected", "true");
});

test("changing tabs drops the selection so bulk delete cannot reach hidden recordings", async ({ page }) => {
    const deleted = await openRecordings(page, "/", [recording("web", "Board meeting"), recording("agent", "Site visit", ["laptop"])]);
    await page.getByRole("heading", { name: "Board meeting" }).click({ modifiers: ["Shift"] });
    await expect(page.getByText("Selected", { exact: true })).toBeVisible();
    await page.getByRole("tab", { name: "CLI" }).click();
    await expect(page.getByText("Selected", { exact: true })).toBeHidden();

    await page.getByRole("heading", { name: "Site visit" }).click({ modifiers: ["Shift"] });
    await selectionBar(page).getByRole("button").nth(2).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
    await expect.poll(() => deleted).toEqual(["agent"]);
    await expectCounts(page, 1, 1, 0);
});

test("the logo returns to the tab a recording was opened from", async ({ page }) => {
    await openRecordings(page, "/", [recording("web", "Board meeting"), recording("agent", "Site visit", ["laptop"])]);
    await page.getByRole("tab", { name: "CLI" }).click();
    await page.getByRole("heading", { name: "Site visit" }).click();
    // The address changes before the recording's page replaces this one and its logo.
    await expect(page.getByTestId("audio-detail-media-header")).toBeVisible();
    await page.getByRole("img", { name: "Jotist" }).click();
    await expect(page.getByRole("tab", { name: "CLI" })).toHaveAttribute("aria-selected", "true");
    await expect(page.getByRole("tabpanel").getByRole("heading")).toHaveText(["Site visit"]);
});

test("an empty CLI tab explains itself and links to setup", async ({ page }) => {
    await openRecordings(page, "/?view=cli", [recording("web", "Board meeting")]);
    await expect(page.getByRole("heading", { name: "No CLI recordings yet" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Set up the CLI" })).toHaveAttribute("href", "/settings?tab=cli");
});

test("setup shows the commands for the computer that will run the CLI", async ({ page }) => {
    // As on a server opened by its LAN address, where the clipboard API is missing.
    await page.addInitScript(() => Object.defineProperty(navigator, "clipboard", { value: undefined }));
    await openRecordings(page, "/settings/cli", []);
    const origin = new URL(page.url()).origin;
    await expect(page.getByRole("tab", { name: "macOS and Linux" })).toHaveAttribute("aria-selected", "true");
    await expect(page.getByText(`curl -fsSL '${origin}/install.sh' | sh -s -- '${origin}'`)).toBeVisible();
    await expect(page.getByText("sudo jotist start")).toBeVisible();

    await page.getByRole("tab", { name: "Windows" }).click();
    await expect(page.getByText(`$env:JOTIST_SERVER_URL='${origin}'; irm "$env:JOTIST_SERVER_URL/install.ps1" | iex`)).toBeVisible();
    await expect(page.getByText("sudo jotist start")).toHaveCount(0);
    await expect(page.getByText("PowerShell as administrator")).toBeVisible();
    await page.getByRole("button", { name: "Copy" }).click();
    await expect(page.getByRole("button", { name: "Copied" })).toBeFocused();
    await page.getByRole("tab", { name: "macOS and Linux" }).click();
    await page.evaluate(() => { document.execCommand = () => false; });
    await page.getByRole("button", { name: "Copy" }).click();
    await expect(page.getByText("Your browser blocked copying.")).toBeVisible();

    // A command that is cut off can look complete, so none may need scrolling.
    expect(await page.locator("pre").evaluateAll((commands) => commands.filter((command) => command.scrollWidth > command.clientWidth))).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
});
