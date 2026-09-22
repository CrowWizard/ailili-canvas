let activeSessionId = 0;

export function beginAccountSyncSession() {
    activeSessionId += 1;
    return activeSessionId;
}

export function invalidateAccountSyncSession() {
    activeSessionId += 1;
}

export function isActiveAccountSyncSession(sessionId: number) {
    return sessionId === activeSessionId;
}

export function getAccountSyncSessionId() {
    return activeSessionId;
}
