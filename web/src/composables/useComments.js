// The comments on the files. verso keeps them on its machine, for a person or an
// agent to read with "verso --comments".
import { computed, ref, shallowRef, watch } from 'vue'

export function useComments(api, path, onError) {
  const all = shallowRef([])
  const enabled = ref(false)
  let latest = 0

  // Those of the open file.
  const list = computed(() => all.value.filter(comment => comment.path === path()))

  async function load() {
    const request = ++latest
    try {
      const answer = await api.getComments()
      if (request !== latest)
        return
      all.value = answer.comments
      enabled.value = answer.enabled
    }
    catch {
      // Comments are an extra: the document opens without them.
      if (request === latest)
        all.value = []
    }
  }

  watch(path, load)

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

  return { all, list, enabled, counts, load, add, resolve }
}
