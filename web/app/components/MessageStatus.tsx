"use client";

import { Check, CheckCheck } from "lucide-react";

type Props = {
    sent: boolean;
    read: boolean;
};

export default function MessageStatus({ sent, read }: Props) {
    if (read) {
        return <CheckCheck className="h-3.5 w-3.5 opacity-100" />;
    }
    if (sent) {
        return <Check className="h-3.5 w-3.5 opacity-60" />;
    }
    return null;
}
