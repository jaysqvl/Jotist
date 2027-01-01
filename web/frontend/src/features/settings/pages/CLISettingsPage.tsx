import { Layout } from '@/components/Layout'
import { CLISettingsTab } from '../components/CLISettingsTab'

export function CLISettings() {
    return (
        <Layout>
            <div className="max-w-3xl mx-auto">
                <h1 className="text-3xl font-bold text-carbon-900 dark:text-white mb-8">
                    Jotist CLI
                </h1>
                <CLISettingsTab />
            </div>
        </Layout>
    )
}
