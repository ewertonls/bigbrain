// The mounted pane owns this timer. Leaving Settings releases it and a
// transfer never keeps a command handler busy while the user tries to cancel.
export default function InstallProgress(props, surface) {
  surface.every(800, () => surface.post({ job: props.job }))
  return surface.elements.Text({ children: props.label })
}
