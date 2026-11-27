
const API = '';

//Утилита

const $ = (sel) => document.querySelector(sel);

function formatSize(bytes) {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    return (bytes / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
}

function formatDate(iso) {
    const d = new Date(iso);
    if (isNaN(d)) return iso;
    return d.toLocaleString('ru-RU', {
        year: 'numeric', month: '2-digit', day: '2-digit',
        hour: '2-digit', minute: '2-digit'
    });
}

function setStatus(el, text, kind) {
    el.textContent = text;
    el.className = 'status' + (kind ? ' ' + kind : '');
}

function updateFileInfo() {
    const info = $('#fileInputInfo');
    const files = $('#fileInput').files;
    if (!files || files.length === 0) {
        info.textContent = 'Файлы не выбраны';
        return;
    }
    if (files.length === 1) {
        info.textContent = files[0].name + ' (' + formatSize(files[0].size) + ')';
    } else {
        let total = 0;
        for (const f of files) total += f.size;
        info.textContent = 'Выбрано файлов: ' + files.length + ' (' + formatSize(total) + ')';
    }
}

//Список

async function loadFiles() {
    const tbody = $('#filesBody');
    const status = $('#listStatus');
    setStatus(status, 'Загрузка...', '');

    try {
        const res = await fetch(API + '/api/files');
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const files = await res.json();

        if (!Array.isArray(files) || files.length === 0) {
            tbody.innerHTML = '<tr><td colspan="5" class="empty">Файлов пока нет</td></tr>';
            setStatus(status, '');
            return;
        }

        tbody.innerHTML = '';
        for (const f of files) {
            const tr = document.createElement('tr');

            const tdCheck = document.createElement('td');
            const cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.value = String(f.id);
            cb.className = 'file-check';
            tdCheck.appendChild(cb);

            const tdName = document.createElement('td');
            tdName.className = 'file-name';
            tdName.textContent = f.fileName;

            const tdSize = document.createElement('td');
            tdSize.className = 'file-size';
            tdSize.textContent = formatSize(f.fileSize);

            const tdDate = document.createElement('td');
            tdDate.className = 'file-date';
            tdDate.textContent = formatDate(f.uploadDate);

            const tdActions = document.createElement('td');
            const a = document.createElement('a');
            a.className = 'download';
            a.href = API + '/api/files/' + encodeURIComponent(f.id) + '/download';
            a.textContent = 'Скачать';
            tdActions.appendChild(a);

            tr.append(tdCheck, tdName, tdSize, tdDate, tdActions);
            tbody.appendChild(tr);
        }

        setStatus(status, 'Загружено файлов: ' + files.length, 'success');
    } catch (e) {
        console.error(e);
        tbody.innerHTML = '<tr><td colspan="5" class="empty">Ошибка загрузки списка</td></tr>';
        setStatus(status, 'Ошибка: ' + e.message, 'error');
    }
}

//Загрузка
async function uploadFiles() {
    const input = $('#fileInput');
    const status = $('#uploadStatus');
    const progress = $('#uploadProgress');
    const btn = $('#uploadBtn');

    const files = input.files;
    if (!files || files.length === 0) {
        setStatus(status, 'Выберите файлы', 'error');
        return;
    }

    const form = new FormData();
    for (const f of files) {
        form.append('files', f);
    }

    btn.disabled = true;
    progress.hidden = false;
    progress.value = 0;
    setStatus(status, 'Загрузка...', '');

    try {
        // XMLHttpRequest нужен для отслеживания прогресса (fetch этого не умеет для upload).
        const result = await new Promise((resolve, reject) => {
            const xhr = new XMLHttpRequest();
            xhr.open('POST', API + '/api/files');
            xhr.upload.onprogress = (e) => {
                if (e.lengthComputable) {
                    progress.value = Math.round((e.loaded / e.total) * 100);
                }
            };
            xhr.onload = () => {
                if (xhr.status >= 200 && xhr.status < 300) {
                    try { resolve(JSON.parse(xhr.responseText)); }
                    catch { resolve(null); }
                } else {
                    reject(new Error('HTTP ' + xhr.status + ': ' + xhr.responseText));
                }
            };
            xhr.onerror = () => reject(new Error('network error'));
            xhr.send(form);
        });

        const count = Array.isArray(result) ? result.length : files.length;
        setStatus(status, 'Успешно загружено: ' + count, 'success');
        input.value = '';
        updateFileInfo();
        await loadFiles();
    } catch (e) {
        console.error(e);
        setStatus(status, 'Ошибка: ' + e.message, 'error');
    } finally {
        btn.disabled = false;
        progress.hidden = true;
    }
}

//Удаление

async function deleteSelected() {
    const status = $('#listStatus');
    const checks = Array.from(document.querySelectorAll('.file-check:checked'));
    if (checks.length === 0) {
        setStatus(status, 'Ничего не выбрано', 'error');
        return;
    }

    const ids = checks.map(cb => Number(cb.value));
    if (!confirm('Удалить файлов: ' + ids.length + '?')) return;

    try {
        const res = await fetch(API + '/api/files', {
            method: 'DELETE',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(ids)
        });
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const result = await res.json();

        const deleted = result.deleted ? result.deleted.length : 0;
        const errors = result.errors ? Object.keys(result.errors).length : 0;
        if (errors > 0) {
            setStatus(status, 'Удалено: ' + deleted + ', ошибок: ' + errors, 'error');
        } else {
            setStatus(status, 'Удалено: ' + deleted, 'success');
        }
        await loadFiles();
    } catch (e) {
        console.error(e);
        setStatus(status, 'Ошибка удаления: ' + e.message, 'error');
    }
}

// Инициализация

document.addEventListener('DOMContentLoaded', () => {
    $('#uploadBtn').addEventListener('click', uploadFiles);
    $('#refreshBtn').addEventListener('click', loadFiles);
    $('#deleteBtn').addEventListener('click', deleteSelected);
    $('#fileInput').addEventListener('change', updateFileInfo);

    $('#selectAll').addEventListener('change', (e) => {
        document.querySelectorAll('.file-check').forEach(cb => { cb.checked = e.target.checked; });
    });

    loadFiles();
});