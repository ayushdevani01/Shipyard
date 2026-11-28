// Shipyard dev preview bridge; protocol shared with the Next.js element-click bridge.
export function toRelativePath(sourcePath, projectRoot = undefined) {
    const normalized = sourcePath.replace(/\\/g, '/');
    const root = projectRoot?.replace(/\\/g, '/').replace(/\/+$/, '');
    let relative = normalized;
    if (root) {
        const prefix = `${root}/`;
        const windowsPath = /^[a-z]:\//i.test(root);
        const matchesRoot = windowsPath
            ? normalized.toLowerCase().startsWith(prefix.toLowerCase())
            : normalized.startsWith(prefix);
        if (matchesRoot)
            relative = normalized.slice(prefix.length);
    }
    if (!relative || relative.length > 1024 || /(^\/|:|(^|\/)\.{1,2}(\/|$)|\/\/|[\r\n\0])/.test(relative))
        return null;
    if (relative.split('/').includes('node_modules'))
        return null;
    return relative;
}
export function parseLocator(value, projectRoot = undefined) {
    const match = value.match(/^(.+):(\d+):(\d+)$/);
    if (!match)
        return null;
    const file = toRelativePath(match[1], projectRoot);
    const line = Number(match[2]);
    const col = Number(match[3]);
    if (!file || !Number.isSafeInteger(line) || !Number.isSafeInteger(col) || line < 1 || col < 1)
        return null;
    return { file, line, col };
}
function resolveParentOrigin() {
    const fromQuery = new URLSearchParams(window.location.search).get('parentOrigin');
    const candidate = fromQuery?.trim() || undefined;
    if (!candidate)
        return null;
    try {
        const url = new URL(candidate);
        if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password)
            return null;
        return url.origin;
    }
    catch {
        return null;
    }
}
function connect() {
    const parentOrigin = resolveParentOrigin();
    if (!parentOrigin || window.parent === window)
        return;
    let picking = false;
    let multiple = false;
    let hovered = null;
    const host = document.createElement('div');
    host.setAttribute('data-shipyard-inspector', '');
    host.setAttribute('data-picker-mode', 'interact');
    host.style.cssText = 'position:fixed;inset:0;pointer-events:none;z-index:2147483647;';
    const shadow = host.attachShadow({ mode: 'closed' });
    const outline = document.createElement('div');
    outline.style.cssText = 'display:none;position:fixed;box-sizing:border-box;border:2px solid #a78bfa;background:#a78bfa0a;border-radius:3px;pointer-events:none;';
    const label = document.createElement('span');
    label.style.cssText = 'position:absolute;left:-2px;top:-26px;max-width:min(450px,80vw);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;border-radius:4px;padding:4px 7px;background:#18181b;color:#fafafa;box-shadow:0 2px 8px #0004;font:11px/16px ui-monospace,monospace;';
    outline.append(label);
    shadow.append(outline);
    document.body.append(host);
    function send(data) {
        window.parent.postMessage(data, parentOrigin);
    }
    function clearHighlight() {
        hovered = null;
        outline.style.display = 'none';
    }
    function updateHighlight() {
        if (!hovered?.isConnected) {
            clearHighlight();
            return;
        }
        const rect = hovered.getBoundingClientRect();
        const location = parseLocator(hovered.getAttribute('data-locatorjs') || '');
        Object.assign(outline.style, {
            display: 'block', left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px`, height: `${rect.height}px`,
            borderStyle: location ? 'solid' : 'dashed', borderColor: location ? '#a78bfa' : '#a1a1aa',
        });
        label.style.top = rect.top < 30 ? '2px' : '-26px';
        label.textContent = location ? `${hovered.tagName.toLowerCase()} · ${location.file}:${location.line}` : 'No source location · try another element';
    }
    function setMode(enabled, allowMultiple = false) {
        picking = enabled;
        multiple = enabled && allowMultiple;
        host.setAttribute('data-picker-mode', enabled ? 'select' : 'interact');
        clearHighlight();
        send({ type: 'shipyard:picker_state', enabled });
    }
    function handleMode(event) {
        if (event.source !== window.parent || event.origin !== parentOrigin || !event.data || typeof event.data !== 'object')
            return;
        if (event.data.type === 'shipyard:picker_ping') {
            send({ type: 'shipyard:picker_ready', pointSelection: true, enabled: picking });
        }
        else if (event.data.type === 'shipyard:picker' && typeof event.data.enabled === 'boolean') {
            setMode(event.data.enabled, event.data.multiple === true);
        }
        else if (event.data.type === 'shipyard:picker_point' && picking) {
            if (event.data.action === 'leave') {
                clearHighlight();
                return;
            }
            const { x, y, action } = event.data;
            if (!['move', 'select'].includes(action) || !Number.isFinite(x) || !Number.isFinite(y) ||
                x < 0 || y < 0 || x >= window.innerWidth || y >= window.innerHeight)
                return;
            const target = document.elementFromPoint(x, y);
            if (!target)
                return;
            if (action === 'move') {
                hovered = target.closest('[data-locatorjs]') || target;
                updateHighlight();
            }
            else {
                selectElement(target);
            }
        }
    }
    function handleMove(event) {
        if (!picking || !(event.target instanceof Element))
            return;
        hovered = event.target.closest('[data-locatorjs]') || event.target;
        updateHighlight();
    }
    function handleClick(event) {
        if (!picking)
            return;
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        if (!(event.target instanceof Element))
            return;
        selectElement(event.target);
    }
    function selectElement(target) {
        const element = target.closest('[data-locatorjs]');
        const location = element && parseLocator(element.getAttribute('data-locatorjs') || '');
        if (!element || !location) {
            send({ type: 'shipyard:picker_error', code: 'source_unavailable' });
            return;
        }
        if (!multiple)
            setMode(false);
        send({
            type: 'shipyard:element_click', ...location, tag: element.tagName.toLowerCase(),
            text: element.textContent?.trim().slice(0, 500),
        });
    }
    function handleKey(event) {
        if (picking && event.key === 'Escape') {
            event.preventDefault();
            setMode(false);
        }
    }
    function handleLeave() { if (picking)
        clearHighlight(); }
    window.addEventListener('click', handleClick, true);
    window.addEventListener('mousemove', handleMove, true);
    window.addEventListener('message', handleMode);
    window.addEventListener('keydown', handleKey, true);
    window.addEventListener('scroll', updateHighlight, true);
    window.addEventListener('resize', updateHighlight);
    document.documentElement.addEventListener('mouseleave', handleLeave);
    send({ type: 'shipyard:picker_ready', pointSelection: true, enabled: picking });
    return () => {
        host.remove();
        window.removeEventListener('click', handleClick, true);
        window.removeEventListener('mousemove', handleMove, true);
        window.removeEventListener('message', handleMode);
        window.removeEventListener('keydown', handleKey, true);
        window.removeEventListener('scroll', updateHighlight, true);
        window.removeEventListener('resize', updateHighlight);
        document.documentElement.removeEventListener('mouseleave', handleLeave);
    };
}
if (document.readyState === "loading")
    document.addEventListener("DOMContentLoaded", connect, { once: true });
else
    connect();
