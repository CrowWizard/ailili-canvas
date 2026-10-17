export class LoginRequiredError extends Error {
    readonly status = 401;

    constructor(message = "请先登录后再使用此功能") {
        super(message);
        this.name = "LoginRequiredError";
    }
}

export class StaleSessionError extends Error {
    constructor() {
        super("登录状态已变更，请重新发起操作");
        this.name = "StaleSessionError";
    }
}
