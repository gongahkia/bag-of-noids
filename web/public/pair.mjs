const form = document.getElementById('pair-form');
const status = document.getElementById('pair-status');
form.addEventListener('submit', async event => {
  event.preventDefault();
  const button = form.querySelector('button');
  button.disabled = true;
  status.textContent = 'Pairing…';
  try {
    const response = await fetch('/api/pair', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code: form.code.value, name: form.name.value }) });
    const result = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(result.error || 'Pairing failed.');
    status.textContent = 'Paired. Opening Bag of Noids…';
    location.replace('/');
  } catch (error) {
    status.textContent = error.message;
    button.disabled = false;
  }
});
