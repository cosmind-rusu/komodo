const komodoById = komodoId => document.getElementById(komodoId);
const komodoModes = document.querySelectorAll('[data-mode]');
const komodoHttp = ['command','local','public','hint'].map(komodoId => komodoById(komodoId).textContent);
const komodoTcp = [
  './komodo --tcp 22', 'localhost:22 (TCP)', 'tcp://tudominio.com:20000',
  'Ejemplo con KOMODO_TCP_PORT_RANGE y KOMODO_TCP_LISTEN_HOST configurados para acceso público.'
];
for (const komodoMode of komodoModes) {
  komodoMode.onclick = () => {
    for (const komodoButton of komodoModes) komodoButton.setAttribute('aria-pressed', komodoButton === komodoMode);
    const komodoExample = komodoMode.dataset.mode === 'http' ? komodoHttp : komodoTcp;
    ['command','local','public','hint'].forEach((komodoId, komodoI) => komodoById(komodoId).textContent = komodoExample[komodoI]);
  };
}

for (const komodoButton of document.querySelectorAll('[data-copy]')) {
  const komodoLabel = komodoButton.textContent;
  let komodoTimer;
  komodoButton.onclick = async () => {
    const komodoSource = komodoById(komodoButton.dataset.copy);
    try {
      await navigator.clipboard.writeText(komodoSource.textContent);
      komodoButton.textContent = 'Copiado';
    } catch {
      komodoDialog.close();
      komodoSource.scrollIntoView({block:'center'});
      const komodoRange = document.createRange();
      komodoRange.selectNodeContents(komodoSource);
      getSelection().removeAllRanges();
      getSelection().addRange(komodoRange);
      komodoButton.textContent = 'Copia manual';
    }
    clearTimeout(komodoTimer);
    komodoTimer = setTimeout(() => komodoButton.textContent = komodoLabel, 1600);
  };
}

const komodoDialog = document.querySelector('dialog');
const komodoInput = komodoDialog.querySelector('input');
const komodoOptions = [...komodoDialog.querySelectorAll(':scope > a, :scope > button')];
komodoById('search').onclick = () => komodoDialog.showModal();
for (const komodoLink of komodoDialog.querySelectorAll('a')) komodoLink.onclick = () => komodoDialog.close();
komodoInput.oninput = () => {
  for (const komodoItem of komodoOptions) komodoItem.hidden = !komodoItem.textContent.toLowerCase().includes(komodoInput.value.toLowerCase().trim());
  komodoDialog.querySelector('p').hidden = komodoOptions.some(komodoItem => !komodoItem.hidden);
};
komodoDialog.onclose = () => {
  komodoInput.value = '';
  komodoInput.oninput();
};
document.addEventListener('keydown', komodoEvent => {
  if ((komodoEvent.ctrlKey || komodoEvent.metaKey) && komodoEvent.key.toLowerCase() === 'k') {
    komodoEvent.preventDefault();
    komodoDialog.open ? komodoDialog.close() : komodoDialog.showModal();
  } else if (komodoDialog.open) {
    const komodoItems = komodoOptions.filter(komodoItem => !komodoItem.hidden);
    if (komodoEvent.key === 'Enter' && document.activeElement === komodoInput) {
      komodoEvent.preventDefault();
      komodoItems[0]?.click();
    }
    if (komodoEvent.key === 'ArrowDown' || komodoEvent.key === 'ArrowUp') {
      komodoEvent.preventDefault();
      const komodoIndex = komodoItems.indexOf(document.activeElement);
      const komodoNext = komodoEvent.key === 'ArrowDown' ? komodoIndex + 1 : komodoIndex <= 0 ? komodoItems.length - 1 : komodoIndex - 1;
      komodoItems[komodoNext % komodoItems.length]?.focus();
    }
  }
});

const komodoTerminalSwitch = komodoById('switch');
komodoTerminalSwitch.onclick = () => {
  const komodoEnabled = document.body.classList.toggle('technical');
  komodoTerminalSwitch.setAttribute('aria-checked', String(komodoEnabled));
};
