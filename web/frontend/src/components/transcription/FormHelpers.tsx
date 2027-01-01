import { useId, type ReactNode } from "react";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Slider } from "@/components/ui/slider";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select";
import {
    Accordion,
    AccordionContent,
    AccordionItem,
    AccordionTrigger,
} from "@/components/ui/accordion";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Info } from "lucide-react";

// ============================================================================
// Shared CSS class constants for form inputs
// ============================================================================

export const inputClassName = `
  h-11 bg-[var(--bg-main)] border border-[var(--border-subtle)] rounded-xl
  text-[var(--text-primary)] placeholder:text-[var(--text-tertiary)]
  focus:border-[var(--brand-solid)] focus:ring-2 focus:ring-[var(--brand-solid)]/20
  transition-all duration-200 motion-reduce:transition-none
  [color-scheme:light] dark:[color-scheme:dark]
`;

const selectTriggerClassName = `
  h-11 bg-[var(--bg-main)] border border-[var(--border-subtle)] rounded-xl
  text-[var(--text-primary)] shadow-none
  focus:border-[var(--brand-solid)] focus:ring-2 focus:ring-[var(--brand-solid)]/20
`;

const selectContentClassName = `
  bg-[var(--bg-card)] border border-[var(--border-subtle)] rounded-xl
`;

const selectItemClassName = `
  text-[var(--text-primary)] rounded-lg mx-1 cursor-pointer
  focus:bg-[var(--brand-light)] focus:text-[var(--brand-solid)]
`;

interface FormFieldProps {
    label: string;
    htmlFor?: string;
    description?: string;
    optional?: boolean;
    children: ReactNode;
}

/**
 * FormField - A consistent wrapper for form inputs with optional tooltip description
 * Follows Jotist design system
 */
export function FormField({ label, htmlFor, description, optional, children }: FormFieldProps) {
    return (
        <div className="min-w-0 space-y-2">
            <div className="flex min-w-0 items-center gap-2">
                <Label
                    htmlFor={htmlFor}
                    className="text-sm font-medium text-[var(--text-primary)]"
                >
                    {label}
                    {optional && (
                        <span className="ml-1 text-[var(--text-tertiary)] font-normal">(optional)</span>
                    )}
                </Label>
                {description && (
                    <Popover>
                        <PopoverTrigger asChild>
                            <button type="button" aria-label={`About ${label}`} className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-[var(--text-tertiary)] hover:bg-[var(--bg-main)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--brand-solid)]"><Info className="h-4 w-4" /></button>
                        </PopoverTrigger>
                        <PopoverContent
                            className="w-80 max-w-[calc(100vw-2rem)] bg-[var(--bg-card)] border border-[var(--border-subtle)] rounded-xl p-4"
                            style={{ boxShadow: 'var(--shadow-float)' }}
                        >
                            <p className="text-sm text-[var(--text-secondary)] leading-relaxed">{description}</p>
                        </PopoverContent>
                    </Popover>
                )}
            </div>
            {children}
        </div>
    );
}

interface SectionProps {
    title: string;
    description?: string;
    children: ReactNode;
    className?: string;
}

/**
 * Section - A grouped section with title and optional description
 */
export function Section({ title, description, children, className = "" }: SectionProps) {
    return (
        <div className={`min-w-0 space-y-4 ${className}`}>
            <div>
                <h3 className="text-base font-semibold text-[var(--text-primary)]">{title}</h3>
                {description && (
                    <p className="text-sm text-[var(--text-secondary)] mt-1">{description}</p>
                )}
            </div>
            {children}
        </div>
    );
}

interface InfoBannerProps {
    variant: 'info' | 'warning' | 'success';
    title: string;
    children: ReactNode;
}

/**
 * InfoBanner - Alert/notice banner with consistent styling
 */
export function InfoBanner({ variant, title, children }: InfoBannerProps) {
    const styles = {
        info: {
            bg: 'bg-[var(--brand-light)]',
            border: 'border-[var(--brand-solid)]/20',
            icon: 'text-[var(--brand-solid)]',
            title: 'text-[var(--text-primary)]',
        },
        warning: {
            bg: 'bg-[var(--warning-translucent)]',
            border: 'border-[var(--warning-solid)]/20',
            icon: 'text-[var(--warning-solid)]',
            title: 'text-[var(--text-primary)]',
        },
        success: {
            bg: 'bg-[var(--success-translucent)]',
            border: 'border-[var(--success-solid)]/20',
            icon: 'text-[var(--success-solid)]',
            title: 'text-[var(--text-primary)]',
        },
    };

    const s = styles[variant];
    const icon = variant === 'warning' ? '⚠️' : variant === 'success' ? '✓' : 'ℹ️';

    return (
        <div className={`p-4 rounded-xl border ${s.bg} ${s.border}`}>
            <div className="flex items-start gap-3">
                <span className={`mt-0.5 ${s.icon}`}>{icon}</span>
                <div>
                    <h4 className={`text-sm font-medium ${s.title} mb-1`}>{title}</h4>
                    <div className="text-sm text-[var(--text-secondary)]">{children}</div>
                </div>
            </div>
        </div>
    );
}

// ============================================================================
// Composite Field Helpers
// ============================================================================

/**
 * SelectField - FormField + Select boilerplate in one component.
 * Accepts either {value, label}[] objects or plain string[] arrays.
 */
export function SelectField({ label, description, optional, value, onValueChange, options }: {
    label: string;
    description?: string;
    optional?: boolean;
    value: string;
    onValueChange: (value: string) => void;
    options: readonly { value: string; label: string; description?: string; disabled?: boolean }[] | string[];
}) {
    const id = useId();
    const selected = options.find((option) => typeof option !== "string" && option.value === value);
    const detailed = options.some((option) => typeof option !== "string" && option.description);
    return (
        <FormField label={label} htmlFor={id} description={description} optional={optional}>
            <Select value={value} onValueChange={onValueChange}>
                <SelectTrigger id={id} className={`${selectTriggerClassName} w-full min-w-0 [&_[data-slot=select-value]]:truncate`}>
                    <SelectValue>{detailed && selected && typeof selected !== "string" ? selected.label : undefined}</SelectValue>
                </SelectTrigger>
                <SelectContent className={`${selectContentClassName} max-w-[calc(100vw-2rem)] ${detailed ? "w-[var(--radix-select-trigger-width)] max-w-[calc(100vw-2rem)]" : ""}`}>
                    {options.map((opt) => {
                        const v = typeof opt === 'string' ? opt : opt.value;
                        const l = typeof opt === 'string' ? opt : opt.label;
                        return <SelectItem key={v} value={v} textValue={l} disabled={typeof opt !== "string" && opt.disabled} className={`${selectItemClassName} ${detailed ? "mx-0 py-2.5" : ""}`}>
                            {typeof opt !== "string" && opt.description ? <span className="block min-w-0 whitespace-normal">
                                <span className="block font-medium leading-5">{l}</span>
                                <span className="mt-1 block text-xs leading-5 text-[var(--text-secondary)]">{opt.description}</span>
                            </span> : l}
                        </SelectItem>;
                    })}
                </SelectContent>
            </Select>
        </FormField>
    );
}

/**
 * SwitchField - Switch toggle with label in a consistent layout.
 */
export function SwitchField({ id, label, description, checked, onCheckedChange }: {
    id: string;
    label: string;
    description?: string;
    checked: boolean;
    onCheckedChange: (checked: boolean) => void;
}) {
    return (
        <div className="flex min-h-11 min-w-0 items-center gap-3">
            <Switch className="shrink-0" id={id} checked={checked} onCheckedChange={onCheckedChange} />
            <div className="flex min-w-0 items-center gap-2">
                <label htmlFor={id} className="text-sm text-[var(--text-primary)] cursor-pointer">
                    {label}
                </label>
                {description && (
                    <Popover>
                        <PopoverTrigger asChild>
                            <button type="button" aria-label={`About ${label}`} className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-[var(--text-tertiary)] hover:bg-[var(--bg-main)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--brand-solid)]"><Info className="h-4 w-4" /></button>
                        </PopoverTrigger>
                        <PopoverContent
                            className="w-80 max-w-[calc(100vw-2rem)] bg-[var(--bg-card)] border border-[var(--border-subtle)] rounded-xl p-4"
                            style={{ boxShadow: 'var(--shadow-float)' }}
                        >
                            <p className="text-sm text-[var(--text-secondary)] leading-relaxed">{description}</p>
                        </PopoverContent>
                    </Popover>
                )}
            </div>
        </div>
    );
}

/**
 * SliderField - FormField + Slider with min/max range labels and current value display.
 */
export function SliderField({ label, value, onValueChange, min, max, step }: {
    label: string;
    value: number;
    onValueChange: (value: number) => void;
    min: number;
    max: number;
    step: number;
}) {
    return (
        <div className="space-y-3">
            <FormField label={label}>
                <Slider
                    value={[value]}
                    onValueChange={(v) => onValueChange(v[0])}
                    min={min}
                    max={max}
                    step={step}
                    className="w-full"
                />
                <div className="flex justify-between text-xs text-[var(--text-tertiary)]">
                    <span>{min}</span>
                    <span className="font-medium text-[var(--text-primary)]">{value}</span>
                    <span>{max}</span>
                </div>
            </FormField>
        </div>
    );
}

/**
 * AdvancedAccordion - Collapsible "Advanced Settings" section.
 */
export function AdvancedAccordion({ children }: { children: ReactNode }) {
    return (
        <Accordion type="single" collapsible className="w-full">
            <AccordionItem value="advanced" className="border border-[var(--border-subtle)] rounded-xl px-4">
                <AccordionTrigger className="text-sm font-medium text-[var(--text-primary)] hover:no-underline py-4">
                    Advanced Settings
                </AccordionTrigger>
                <AccordionContent className="pb-4 space-y-4">
                    {children}
                </AccordionContent>
            </AccordionItem>
        </Accordion>
    );
}
