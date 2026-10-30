import assert from "node:assert/strict";
import test from "node:test";

import { isFailedVideoStatus, shouldFetchProtectedVideoContent } from "./video-status.ts";

test("provider FAILURE aliases are terminal and never trigger protected content download", () => {
    for (const status of ["FAILURE", "failed", "fail", "error", "canceled"]) {
        assert.equal(isFailedVideoStatus(status), true, status);
        assert.equal(shouldFetchProtectedVideoContent({ status, hasStorageKey: false, hasPlayableUrl: false, allowProgressFallback: true }), false, status);
        assert.equal(shouldFetchProtectedVideoContent({ status, hasStorageKey: false, hasPlayableUrl: true, allowProgressFallback: true }), false, status);
    }
});

test("protected content downloads wait for successful completion or supported final progress", () => {
    assert.equal(shouldFetchProtectedVideoContent({ status: "processing", hasStorageKey: false, hasPlayableUrl: false, allowProgressFallback: false }), false);
    assert.equal(shouldFetchProtectedVideoContent({ status: "processing", hasStorageKey: false, hasPlayableUrl: false, allowProgressFallback: true }), true);
    assert.equal(shouldFetchProtectedVideoContent({ status: "completed", hasStorageKey: false, hasPlayableUrl: false, allowProgressFallback: false }), true);
    assert.equal(shouldFetchProtectedVideoContent({ status: "completed", hasStorageKey: true, hasPlayableUrl: false, allowProgressFallback: false }), false);
    assert.equal(shouldFetchProtectedVideoContent({ status: "completed", hasStorageKey: false, hasPlayableUrl: true, allowProgressFallback: false }), false);
});
