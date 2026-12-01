import { reactive } from 'vue'

// NOTE: A row becomes draggable only while the mouse is pressed on its handle, so text in
// the row can still be selected and its buttons clicked.
export function useRowDrag(enabled, move) {
  const state = reactive({ armed: null, source: null, target: null })
  const reset = () => Object.assign(state, { armed: null, source: null, target: null })
  function placement(index) {
    if (state.source === null || state.target !== index || state.source === index) return ''
    return state.source > index ? 'drag-over-up' : 'drag-over-down'
  }
  function customRow(record, index) {
    return {
      draggable: state.armed === index,
      class: [state.source === index ? 'drag-source' : '', placement(index)].filter(Boolean).join(' '),
      onDragstart: (event) => {
        if (state.armed !== index) return
        state.source = index
        event.dataTransfer.effectAllowed = 'move'
        event.dataTransfer.setData('text/plain', String(index))
      },
      onDragover: (event) => {
        if (state.source === null) return
        event.preventDefault()
        event.dataTransfer.dropEffect = 'move'
        state.target = index
      },
      onDrop: (event) => {
        if (state.source === null) return
        event.preventDefault()
        const from = state.source
        reset()
        if (from !== index) move(from, index)
      },
      onDragend: reset
    }
  }
  function handle(index) {
    return {
      class: ['drag-handle', enabled() ? '' : 'drag-handle-disabled'],
      onMousedown: () => { if (enabled()) state.armed = index },
      onMouseup: () => { if (state.source === null) state.armed = null }
    }
  }
  return { customRow, handle, state }
}
