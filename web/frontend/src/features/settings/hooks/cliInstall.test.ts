import assert from "node:assert/strict";
import test from "node:test";
import { cliCommands } from "./cliInstall.ts";

const unix = (origin: string) => cliCommands(origin, "unix");
const windows = (origin: string) => cliCommands(origin, "windows");

test("the installer downloads binaries from the same public or LAN server", () => {
    assert.equal(unix("https://notes.example.com").install, "curl -fsSL 'https://notes.example.com/install.sh' | sh -s -- 'https://notes.example.com'");
    assert.equal(unix("http://192.168.10.253:8084").install, "curl -fsSL 'http://192.168.10.253:8084/install.sh' | sh -s -- 'http://192.168.10.253:8084'");
    assert.equal(windows("http://192.168.10.253:8084").install, "$env:JOTIST_SERVER_URL='http://192.168.10.253:8084'; irm \"$env:JOTIST_SERVER_URL/install.ps1\" | iex");
    for (const commands of [unix, windows]) {
        assert.deepEqual(commands("https://notes.example.com/settings?tab=cli"), commands("https://notes.example.com"));
        assert.throws(() => commands("file:///tmp/install.sh"));
        assert.throws(() => commands("https://user:secret@example.com"));
    }
});

test("a remote client signs in to the server that shows the command", () => {
    assert.equal(unix("https://notes.example.com/settings?tab=cli").login, "jotist login --server 'https://notes.example.com'");
    assert.equal(windows("https://notes.example.com/settings?tab=cli").login, "jotist login --server 'https://notes.example.com'");
});
