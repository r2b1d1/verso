// The comments on the open file. verso keeps them on its machine, for a person
// or an agent to read with "verso --comments".
import { computed, ref, shallowRef, watch } from 'vue'

export function useComments(api, path, onError) {
  const list = shallowRef([])
  const enabled = ref(false)
  let latest = 0

  async function load() {
    const request = ++latest
    const file = path()
    if (!file) {
      list.value = []

      return
    }
    try {
      const answer = await api.getComments(file)
      if (request !== latest)
        return
      list.value = answer.comments
      enabled.value = answer.enabled
    }
    catch {
      // Comments are an extra: the document opens without them.
      if (request === latest)
        list.value = []
    }
  }

  watch(path, () => {
    list.value = []
    load()
  })

  async function add(comment) {
    await api.addComment(comment)
    await load()
  }

  async function resolve(id) {
    try {
      await api.resolveComment(id)
    }
    catch (error) {
      if (error?.key !== 'not_found')
        onError(error)
    }
    await load()
  }

  // How many comments each heading has.
  const counts = computed(() => {
    const found = {}
    for (const { heading } of list.value) {
      if (heading)
        found[heading] = (found[heading] ?? 0) + 1
    }

    return found
  })

  return { list, enabled, counts, load, add, resolve }
}
