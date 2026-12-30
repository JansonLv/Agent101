for (const code of document.querySelectorAll('.highlight code')) {
  const button = document.createElement('button')
  button.textContent = '复制'
  button.onclick = async () => {
    try {
      await navigator.clipboard.writeText(code.textContent)
      button.textContent = '已复制'
    } catch {
      window.getSelection().selectAllChildren(code)
      button.textContent = '请手动复制'
    }
    setTimeout(() => { button.textContent = '复制' }, 1600)
  }
  code.closest('.highlight').append(button)
}

const sections = Array.from(document.querySelectorAll('aside a'), link => ({
  link, heading: document.getElementById(decodeURIComponent(link.hash.slice(1)))
}))
let active
function markSection() {
  const next = sections.findLast(({heading}) =>
    heading?.offsetHeight && heading.getBoundingClientRect().top <= 90)?.link
  if (active === next) return
  active?.removeAttribute('aria-current')
  next?.setAttribute('aria-current', 'location')
  active = next
}
window.addEventListener('scroll', markSection, { passive: true })
markSection()
