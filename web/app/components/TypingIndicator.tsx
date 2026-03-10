"use client";

type Props = {
    names: string[];
};

export default function TypingIndicator({ names }: Props) {
    if (names.length === 0) return null;

    const label =
        names.length === 1
            ? `${names[0]} печатает`
            : names.length === 2
                ? `${names[0]} и ${names[1]} печатают`
                : `${names[0]} и ещё ${names.length - 1} печатают`;

    return (
        <div className="flex items-center gap-2 px-4 py-1.5">
            <div className="flex items-center gap-0.5">
                <span className="typing-dot h-1.5 w-1.5 rounded-full bg-primary/60" style={{ animationDelay: "0ms" }} />
                <span className="typing-dot h-1.5 w-1.5 rounded-full bg-primary/60" style={{ animationDelay: "150ms" }} />
                <span className="typing-dot h-1.5 w-1.5 rounded-full bg-primary/60" style={{ animationDelay: "300ms" }} />
            </div>
            <span className="text-xs text-muted-foreground">{label}</span>
        </div>
    );
}
