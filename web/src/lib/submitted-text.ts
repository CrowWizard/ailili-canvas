const punctuationRe = /\p{P}/u;

export function normalizeSubmittedText(value: string) {
    return value.replace(/\s+/gu, (run, offset, source) => {
        if (!/[\r\n]/.test(run)) return run;
        const before = source[offset - 1];
        const after = source[offset + run.length];
        if (before && after && punctuationRe.test(before) && punctuationRe.test(after)) return "";
        for (const character of run) {
            if (character !== "\r" && character !== "\n") return character;
        }
        return "\n";
    });
}
