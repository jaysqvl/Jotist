import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { copyText } from '@/lib/clipboard'
import { cliCommands, type CLISystem } from '../hooks/cliInstall'

const SYSTEMS: Record<CLISystem, string> = { unix: 'macOS and Linux', windows: 'Windows' }

export function CLISettingsTab() {
    // The CLI often goes on another computer than the one showing this page.
    const [system, setSystem] = useState<CLISystem>(navigator.userAgent.includes('Windows') ? 'windows' : 'unix')
    const [copiedCommand, setCopiedCommand] = useState('')
    const [copyFailed, setCopyFailed] = useState(false)
    const commands = cliCommands(window.location.origin, system)
    const copied = copiedCommand === commands.install
    const terminal = system === 'windows' ? 'PowerShell' : 'your terminal'

    const steps = [
        {
            title: 'Authenticate',
            text: 'Link the CLI to your account. This will open your browser for approval.',
            command: commands.login,
        },
        {
            title: 'Transcribe a Recording',
            text: 'Upload a file, transcribe it here with your default profile, and print the transcript in your terminal.',
            command: 'jotist transcribe meeting.m4a',
        },
        {
            title: 'Watch a Folder',
            text: 'Start watching a directory for new audio files.',
            command: commands.watch,
        },
        {
            title: 'Run as Service',
            text: 'Install as a background service to keep watching after restart.' + (system === 'windows' ? ' Open PowerShell as administrator for this.' : ''),
            command: commands.service,
        },
    ]

    const copyInstallCommand = async () => {
        const succeeded = await copyText(commands.install)
        setCopyFailed(!succeeded)
        if (!succeeded) return
        setCopiedCommand(commands.install)
        setTimeout(() => setCopiedCommand(''), 2000)
    }

    return (
        <Tabs value={system} onValueChange={(next) => setSystem(next as CLISystem)} className="gap-6">
            <TabsList aria-label="Computer that will run the CLI" className="h-11 w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-card)] p-1 sm:w-fit">
                {(Object.keys(SYSTEMS) as CLISystem[]).map((key) => (
                    <TabsTrigger
                        key={key}
                        value={key}
                        className="rounded-lg text-gray-600 hover:text-[var(--text-primary)] dark:text-gray-400 dark:hover:text-[var(--text-primary)] sm:px-3 data-[state=active]:bg-brand-50 data-[state=active]:text-brand-700 data-[state=active]:shadow-none dark:data-[state=active]:border-transparent dark:data-[state=active]:bg-brand-900 dark:data-[state=active]:text-brand-300"
                    >
                        {SYSTEMS[key]}
                    </TabsTrigger>
                ))}
            </TabsList>

            <TabsContent value={system} className="space-y-6">
                <div className="bg-[var(--bg-main)]/50 rounded-[var(--radius-card)] shadow-sm border border-[var(--border-subtle)] overflow-hidden p-6">
                    <h2 className="text-xl font-bold text-[var(--text-primary)] mb-4">
                        Installation
                    </h2>
                    <p className="text-[var(--text-secondary)] mb-6">
                        Run this command in {terminal} to install or update the jotist command.
                    </p>
                    <div className="flex flex-col-reverse items-end gap-2 rounded-lg border border-[var(--border-subtle)] bg-[#0f172a] p-2 sm:flex-row sm:items-start">
                        <pre className="w-full min-w-0 flex-1 whitespace-pre-wrap p-2 font-mono text-sm text-gray-300 [overflow-wrap:anywhere]">
                            {commands.install}
                        </pre>
                        <button
                            type="button"
                            onClick={copyInstallCommand}
                            className="shrink-0 px-3 py-1.5 bg-carbon-700 hover:bg-carbon-600 text-white text-xs rounded-md transition-colors flex items-center gap-2"
                        >
                            {copied ? <Check aria-hidden="true" className="size-4 text-green-400" /> : <Copy aria-hidden="true" className="size-4" />}
                            {copied ? 'Copied' : 'Copy'}
                        </button>
                    </div>
                    <p role="status" className={copyFailed ? 'mt-3 text-sm text-[var(--text-secondary)]' : 'sr-only'}>
                        {copyFailed ? 'Your browser blocked copying. Select the command and copy it yourself.' : copied && 'Command copied'}
                    </p>
                </div>

                <div className="grid gap-6 md:grid-cols-2">
                    {steps.map(({ title, text, command }, index) => (
                        <div key={title} className="min-w-0 bg-[var(--bg-main)]/50 rounded-[var(--radius-card)] shadow-sm border border-[var(--border-subtle)] p-6">
                            <h3 className="text-lg font-bold text-[var(--text-primary)] mb-3">
                                {index + 1}. {title}
                            </h3>
                            <p className="text-[var(--text-secondary)] text-sm mb-4">{text}</p>
                            <pre className="whitespace-pre-wrap bg-[var(--bg-card)] rounded p-3 font-mono text-sm text-[var(--text-primary)] border border-[var(--border-subtle)] [overflow-wrap:anywhere]">
                                {command}
                            </pre>
                        </div>
                    ))}
                </div>
            </TabsContent>
        </Tabs>
    )
}
