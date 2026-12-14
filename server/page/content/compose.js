const form = document.querySelector('#compose');
const { post_type, image, link, text } = form.elements;
const preview = document.querySelector('#preview');

function selectType() {
  image.disabled = post_type.value !== 'image';
  link.disabled = post_type.value !== 'link';
  image.required = !image.disabled;
  link.required = !link.disabled;
  text.required = post_type.value === 'regular';
}

function showPreview() {
  if (preview.src) URL.revokeObjectURL(preview.src);
  preview.hidden = true;
  preview.removeAttribute('src');
  image.setCustomValidity('');
  const file = image.files[0];
  if (!file) return;
  if (file.size > 5 * 1024 * 1024) {
    image.setCustomValidity('Choose an image up to 5 MiB.');
    image.reportValidity();
    return;
  }
  preview.src = URL.createObjectURL(file);
}

preview.onload = () => {
  if (preview.naturalWidth * preview.naturalHeight > 16000000) {
    image.setCustomValidity('Choose an image up to 16 megapixels.');
    image.reportValidity();
    return;
  }
  preview.hidden = false;
};
preview.onerror = () => {
  image.setCustomValidity('Choose a valid JPEG or PNG.');
  image.reportValidity();
};
form.addEventListener('change', event => {
  if (event.target.name !== 'post_type') return;
  form.querySelector('.error-box')?.remove();
  selectType();
});
image.addEventListener('change', showPreview);
selectType();
