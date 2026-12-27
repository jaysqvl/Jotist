const quote = (value: string) => `'${value.replaceAll("'", "'\\''")}'`;
const quotePowerShell = (value: string) => `'${value.replaceAll("'", "''")}'`;

function serverOrigin(origin: string): string {
    const url = new URL(origin);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) throw new Error("Invalid Jotist server origin");
    return url.origin;
}

export type CLISystem = "unix" | "windows";

// The settings page must tell the client installer which server supplied the
// script. Docker environment variables never determine a browser origin.
export function cliCommands(origin: string, system: CLISystem) {
    const server = serverOrigin(origin);
    // Without --server, a first login would look for Jotist on the client itself.
    if (system === "windows") return {
        install: `$env:JOTIST_SERVER_URL=${quotePowerShell(server)}; irm "$env:JOTIST_SERVER_URL/install.ps1" | iex`,
        login: `jotist login --server ${quotePowerShell(server)}`,
        watch: "jotist watch $HOME\\Recordings",
        service: "jotist install $HOME\\Recordings\njotist start",
    };
    return {
        install: `curl -fsSL ${quote(`${server}/install.sh`)} | sh -s -- ${quote(server)}`,
        login: `jotist login --server ${quote(server)}`,
        watch: "jotist watch ~/Recordings",
        service: "sudo jotist install ~/Recordings\nsudo jotist start",
    };
}
