// Anatomy MIT: see public/anatomy/LICENSE. Trusted built-in interactions only.
const RADIANS = Math.PI / 180;
function iso([x, y, z], p) {
    const a = p.azimuth * RADIANS,
        e = p.elevation * RADIANS,
        k = p.scale * Math.sqrt(1.6);
    return [p.origin[0] + (x * Math.sin(a) - y * Math.cos(a)) * k, p.origin[1] + ((x * Math.cos(a) + y * Math.sin(a)) * Math.sin(e) - z * Math.cos(e)) * k];
}
function axisVector(p, by) {
    const origin = iso([0, 0, 0], p),
        moved = iso(by, p);
    return moved.map((v, i) => v - origin[i]);
}
function translateAlong(p, by) {
    return `translate(${axisVector(p, by)
        .map((v) => Math.round(v * 100) / 100)
        .join(" ")})`;
}
function lineOnTop(from, to, z, p) {
    return [from, to]
        .map(
            ([x, y], i) =>
                (i ? "L" : "M") +
                iso([x, y, z], p)
                    .map((v) => Math.round(v * 10) / 10)
                    .join(" "),
        )
        .join("");
}

export function mountDial(root) {
    const events = new AbortController();
    const listen = (element, type, listener) => element.addEventListener(type, listener, { signal: events.signal });
    const P = { origin: [297.203782709976, 230.30944034865018], scale: 1.1012318802423664, azimuth: 42, elevation: 30 };
    const BLOCKS = [18, 14, 10];
    const DIAL = [58, 0];
    const DIAL_R = 20,
        DIAL_TOP = 92,
        PER_TURN = 20,
        STEP = 16,
        BLOCK_W = 15.6,
        TIP_R = 2.6,
        BASE = 8;
    const REACH = [36.2, 80.2];
    const stage = root.querySelector(".iso-stage");
    const svg = stage.querySelector("svg");
    const carriage = svg.querySelector('[data-part="carriage"]');
    const plunger = svg.querySelector('[data-part="plunger"]');
    const needle = svg.querySelector('[data-part="needle"]');
    const readout = root.querySelector("[data-readout]");
    const still = window.matchMedia("(prefers-reduced-motion: reduce)");
    const stops = [74.2, 58.2, 42.2];
    const clamp = (value, low, high) => Math.min(high, Math.max(low, value));
    const heightUnder = (cx) => {
        let top = BASE;
        BLOCKS.forEach((height, index) => {
            const from = cx - 24 + STEP * index,
                to = from + BLOCK_W;
            if (to > DIAL[0] - TIP_R && from < DIAL[0] + TIP_R) top = Math.max(top, BASE + height);
        });
        return top;
    };
    const blockUnder = (cx) =>
        BLOCKS.findIndex((_, index) => {
            const from = cx - 24 + STEP * index;
            return DIAL[0] >= from && DIAL[0] <= from + BLOCK_W;
        });
    const needleAt = (turn) => {
        const angle = turn * Math.PI * 2;
        const [x, y] = DIAL;
        return lineOnTop([x - Math.sin(angle) * 3.4, y + Math.cos(angle) * 3.4], [x + Math.sin(angle) * (DIAL_R - 4), y - Math.cos(angle) * (DIAL_R - 4)], DIAL_TOP + 0.2, P);
    };
    let x = 74.2,
        target = x,
        tip = { at: BASE + BLOCKS[0], rate: 0 };
    let frame = 0,
        last = 0,
        clock = 0,
        touring = true,
        visible = false,
        idleTimer = 0;
    const tourAt = (t) => stops[Math.floor(t / 2.2) % stops.length];
    function draw() {
        carriage.setAttribute("transform", translateAlong(P, [x, 0, 0]));
        plunger.setAttribute("transform", translateAlong(P, [0, 0, tip.at]));
        needle.setAttribute("d", needleAt((tip.at - BASE) / PER_TURN));
        const index = blockUnder(x);
        const text = (index < 0 ? "滑块之间" : "滑块 " + (index + 1)) + " · 读数 " + (tip.at - BASE).toFixed(1) + " px";
        if (readout.textContent !== text) readout.textContent = text;
        stage.setAttribute("aria-valuenow", String(Math.round(tip.at - BASE)));
        stage.setAttribute("aria-valuetext", text);
    }
    function tick(now) {
        const dt = last ? Math.min((now - last) / 1000, 1 / 30) : 1 / 60;
        last = now;
        const calm = still.matches;
        if (touring) {
            clock += dt;
            target = tourAt(clock);
        }
        x = calm ? target : x + (target - x) * (1 - Math.exp(-dt / 0.28));
        if (Math.abs(target - x) < 0.01) x = target;
        const want = heightUnder(x);
        const stiff = 420,
            drag = calm ? 2 * Math.sqrt(420) : 26;
        for (let i = 0; i < 4; i++) {
            tip.rate += (((want - tip.at) * stiff - tip.rate * drag) * dt) / 4;
            tip.at += (tip.rate * dt) / 4;
        }
        if (Math.abs(want - tip.at) < 0.005 && Math.abs(tip.rate) < 0.005) {
            tip.at = want;
            tip.rate = 0;
        }
        draw();
        const settled = !touring && x === target && tip.rate === 0 && tip.at === want;
        frame = visible && !settled ? requestAnimationFrame(tick) : 0;
    }
    const run = () => {
        if (!frame && visible) {
            last = 0;
            frame = requestAnimationFrame(tick);
        }
    };
    const steer = (next) => {
        touring = false;
        target = clamp(next, REACH[0], REACH[1]);
        clearTimeout(idleTimer);
        idleTimer = setTimeout(() => {
            touring = !still.matches;
            clock = 0;
            run();
        }, 3600);
        run();
    };
    const observer = new IntersectionObserver(
        (entries) => {
            visible = entries[entries.length - 1].isIntersecting;
            if (visible) run();
        },
        { rootMargin: "120px 0px" },
    );
    observer.observe(stage);
    if (still.matches) touring = false;
    listen(stage, "pointermove", (event) => {
        const box = svg.getBoundingClientRect();
        const share = clamp(((event.clientX - box.left) / box.width - 0.25) / 0.5, 0, 1);
        steer(REACH[0] + share * (REACH[1] - REACH[0]));
    });
    listen(stage, "pointerleave", () => steer(target));
    listen(stage, "keydown", (event) => {
        const here = stops.reduce((best, stop, index) => (Math.abs(stop - target) < Math.abs(stops[best] - target) ? index : best), 0);
        let to = null;
        if (event.key === "ArrowRight" || event.key === "ArrowUp") to = Math.max(0, here - 1);
        if (event.key === "ArrowLeft" || event.key === "ArrowDown") to = Math.min(stops.length - 1, here + 1);
        if (event.key === "Home") to = 0;
        if (event.key === "End") to = stops.length - 1;
        if (to === null) return;
        event.preventDefault();
        steer(stops[to]);
    });
    draw();

    return () => {
        events.abort();
        observer.disconnect();
        cancelAnimationFrame(frame);
        clearTimeout(idleTimer);
    };
}

export function mountComputer(root) {
    const events = new AbortController();
    const listen = (element, type, listener) => element.addEventListener(type, listener, { signal: events.signal });
    const P = { origin: [320.9919631396628, 271.3981152872119], scale: 1.0030616263933012, azimuth: 56, elevation: 30 };
    const KEYS = [
        "`",
        "1",
        "2",
        "3",
        "4",
        "5",
        "6",
        "7",
        "8",
        "9",
        "0",
        "-",
        "=",
        "Backspace",
        "Tab",
        "q",
        "w",
        "e",
        "r",
        "t",
        "y",
        "u",
        "i",
        "o",
        "p",
        "[",
        "]",
        "\\",
        "CapsLock",
        "a",
        "s",
        "d",
        "f",
        "g",
        "h",
        "j",
        "k",
        "l",
        ";",
        "'",
        "Enter",
        "Shift",
        "z",
        "x",
        "c",
        "v",
        "b",
        "n",
        "m",
        ",",
        ".",
        "/",
        "ShiftRight",
        "Alt",
        "Meta",
        " ",
        "NumpadEnter",
        "AltRight",
    ];
    const PHRASES = ["hello, claude", "what is a crt?", "draw it isometric"];
    const MAX_CHARS = 20,
        CRT_MID = 113.5,
        TEXT_X = -32;
    const SHIFTED = { "~": "`", "!": "1", "@": "2", "#": "3", $: "4", "%": "5", "^": "6", "&": "7", "*": "8", "(": "9", ")": "0", _: "-", "+": "=", "{": "[", "}": "]", "|": "\\", ":": ";", '"': "'", "<": ",", ">": ".", "?": "/" };
    const stage = root.querySelector(".iso-stage");
    const svg = stage.querySelector("svg");
    const keyEls = KEYS.map((_, i) => svg.querySelector('[data-key="' + i + '"]'));
    const textEl = svg.querySelector('[data-part="text"]');
    const cursor = svg.querySelector('[data-part="cursor"]');
    const crt = svg.querySelector('[data-part="crt"]');
    const beam = svg.querySelector('[data-part="beam"]');
    const dot = svg.querySelector('[data-part="dot"]');
    const glass = svg.querySelector(".pc-glass");
    const led = svg.querySelector('[data-part="led"]');
    const rockerOn = svg.querySelector('[data-rocker="on"]');
    const rockerOff = svg.querySelector('[data-rocker="off"]');
    const readout = root.querySelector("[data-readout]");
    const status = root.querySelector("[data-status]");
    const still = window.matchMedia("(prefers-reduced-motion: reduce)");
    const DOWN = 2.2;
    const down = axisVector(P, [0, 0, -1]);

    const keyState = KEYS.map(() => ({ at: 0, held: 0 }));
    const active = new Set();
    let line = "",
        lastKey = "",
        power = 1,
        powerClock = 9,
        keysTyped = 0;
    let frame = 0,
        previous = 0,
        visible = false,
        touring = !still.matches,
        idleTimer = 0;
    let tour = { phrase: 0, step: "type", index: 0, wait: 1.4 };

    const indexOf = (code) => KEYS.indexOf(code);
    function press(code, hold = 0.09) {
        const i = indexOf(code);
        if (i < 0) return;
        keyState[i].held = hold;
        active.add(i);
        run();
    }
    function type(char) {
        if (!power) return;
        const lower = char.toLowerCase();
        const code = SHIFTED[char] || lower;
        if (indexOf(code) < 0) return;
        if (SHIFTED[char] || char !== lower) press("Shift", 0.14);
        press(code);
        keysTyped++;
        lastKey = char === " " ? "space" : char;
        if (line.length < MAX_CHARS) line += char;
        write();
    }
    function erase() {
        if (!power) return;
        press("Backspace");
        lastKey = "backspace";
        line = line.slice(0, -1);
        write();
    }
    function enter() {
        if (!power) return;
        press("Enter");
        lastKey = "return";
        line = "";
        write();
    }
    function write() {
        textEl.textContent = "> " + line;
        cursor.setAttribute("x", String(TEXT_X + textEl.getComputedTextLength() + 0.4));
        const text = power ? "开机 · " + line.length + " 字符" + (lastKey ? " · 按键 " + lastKey : "") : "关机";
        if (readout.textContent !== text) readout.textContent = text;
    }
    function setPower(next) {
        if (next === power) return;
        power = next;
        powerClock = still.matches ? 9 : 0;
        rockerOn.style.display = power ? "" : "none";
        rockerOff.style.display = power ? "none" : "";
        led.style.opacity = power ? "" : "0.15";
        status.textContent = power ? "电脑已开机。" : "电脑已关机。";
        write();
        run();
    }
    const ease = (t) => 1 - Math.pow(1 - Math.min(1, Math.max(0, t)), 3);
    function crtFrame() {
        const t = powerClock;
        let sx = 1,
            sy = 1,
            beamAt = 0,
            dotAt = 0,
            lit = power;
        if (power) {
            if (t < 0.14) {
                sx = ease(t / 0.14);
                sy = 0.012;
                beamAt = 1;
            } else if (t < 0.36) {
                sy = 0.012 + 0.988 * ease((t - 0.14) / 0.22);
                beamAt = 1 - ease((t - 0.14) / 0.22);
            }
        } else {
            if (t < 0.1) {
                sy = 1 - 0.988 * ease(t / 0.1);
                beamAt = ease(t / 0.1);
                lit = 1;
            } else if (t < 0.26) {
                sy = 0.012;
                sx = 1 - ease((t - 0.1) / 0.16);
                beamAt = 1;
                lit = 1;
            } else {
                sx = 0;
                sy = 0;
                dotAt = Math.max(0, 1 - (t - 0.26) / 0.5);
            }
        }
        crt.setAttribute("transform", "translate(0 " + -CRT_MID + ") scale(" + sx.toFixed(3) + " " + sy.toFixed(3) + ") translate(0 " + CRT_MID + ")");
        beam.setAttribute("transform", "translate(0 " + -CRT_MID + ") scale(" + Math.max(sx, 0.001).toFixed(3) + " 1) translate(0 " + CRT_MID + ")");
        beam.style.opacity = beamAt.toFixed(2);
        dot.style.opacity = dotAt.toFixed(2);
        glass.toggleAttribute("data-on", !!lit);
        return t > 0.8;
    }
    function tourStep(dt) {
        tour.wait -= dt;
        if (tour.wait > 0) return;
        const phrase = PHRASES[tour.phrase];
        if (tour.step === "type") {
            if (tour.index < phrase.length) {
                type(phrase[tour.index++]);
                tour.wait = 0.09 + Math.random() * 0.11 + (phrase[tour.index - 1] === " " ? 0.08 : 0);
            } else {
                tour.step = "erase";
                tour.wait = 2.4;
            }
        } else if (tour.step === "erase") {
            if (line.length) {
                erase();
                tour.wait = 0.055;
            } else if (tour.phrase === PHRASES.length - 1) {
                tour.step = "off";
                tour.wait = 0.9;
            } else {
                tour.phrase++;
                tour.index = 0;
                tour.step = "type";
                tour.wait = 0.7;
            }
        } else if (tour.step === "off") {
            setPower(0);
            tour.step = "on";
            tour.wait = 1.6;
        } else if (tour.step === "on") {
            setPower(1);
            tour = { phrase: 0, step: "type", index: 0, wait: 1.4 };
        }
    }
    function tick(now) {
        const dt = previous ? Math.min((now - previous) / 1000, 1 / 30) : 1 / 60;
        previous = now;
        const calm = still.matches;
        if (touring) tourStep(dt);
        powerClock += dt;
        const settledCrt = crtFrame();
        for (const i of active) {
            const s = keyState[i];
            s.held = Math.max(0, s.held - dt);
            const want = s.held > 0 ? DOWN : 0;
            s.at = calm ? want : s.at + (want - s.at) * (1 - Math.exp(-dt / (want ? 0.025 : 0.07)));
            if (Math.abs(want - s.at) < 0.01) s.at = want;
            keyEls[i].setAttribute("transform", "translate(" + (down[0] * s.at).toFixed(2) + " " + (down[1] * s.at).toFixed(2) + ")");
            keyEls[i].toggleAttribute("data-down", s.at > 0.6);
            if (!s.held && s.at === 0) active.delete(i);
        }
        const busy = touring || active.size || !settledCrt;
        frame = visible && busy ? requestAnimationFrame(tick) : 0;
    }
    function run() {
        if (!frame && visible) {
            previous = 0;
            frame = requestAnimationFrame(tick);
        }
    }
    function takeOver(switching = false) {
        if (touring) {
            touring = false;
            tour = { phrase: 0, step: "type", index: 0, wait: 1.4 };
            line = "";
            if (!switching) setPower(1);
            write();
        }
        clearTimeout(idleTimer);
        idleTimer = setTimeout(() => {
            if (still.matches) return;
            touring = true;
            line = "";
            setPower(1);
            write();
            run();
        }, 9000);
    }
    const observer = new IntersectionObserver(
        (entries) => {
            visible = entries[entries.length - 1].isIntersecting;
            if (visible) run();
        },
        { rootMargin: "120px 0px" },
    );
    observer.observe(stage);
    listen(stage, "keydown", (event) => {
        if (event.metaKey || event.ctrlKey || event.altKey) return;
        const key = event.key;
        if (key === "Tab") return;
        takeOver(key === "Escape");
        if (key === "Escape") {
            event.preventDefault();
            setPower(power ? 0 : 1);
            return;
        }
        if (key === "Backspace") {
            event.preventDefault();
            erase();
            return;
        }
        if (key === "Enter") {
            event.preventDefault();
            enter();
            return;
        }
        if (key === "Shift") {
            press(event.code === "ShiftRight" ? "ShiftRight" : "Shift", 0.14);
            return;
        }
        if (key.length === 1) {
            event.preventDefault();
            type(key);
        }
    });
    listen(svg, "click", (event) => {
        const key = event.target.closest("[data-key]");
        if (key) {
            takeOver();
            const code = KEYS[Number(key.dataset.key)];
            if (code.length === 1) type(code);
            else if (code === "Backspace") erase();
            else if (code === "Enter" || code === "NumpadEnter") enter();
            else press(code);
            stage.focus({ preventScroll: true });
            return;
        }
        if (event.target.closest('[data-part="computer"]')) {
            takeOver(true);
            setPower(power ? 0 : 1);
            stage.focus({ preventScroll: true });
        }
    });
    write();
    crtFrame();

    return () => {
        events.abort();
        observer.disconnect();
        cancelAnimationFrame(frame);
        clearTimeout(idleTimer);
    };
}
