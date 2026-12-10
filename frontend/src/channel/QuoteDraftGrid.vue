<script setup>
import { ref, shallowRef } from 'vue'
import DataGrid from '../tables/DataGrid.vue'
import { readCSV } from '../tables/csv.js'
import { quoteDraftCSV, quoteDraftSource } from './quoteDraft.js'

const props = defineProps({ projectId: String, busy: Boolean })
const lines = defineModel({ type: Array, required: true })
const grid = ref(null)
const generation = ref(0)
const reading = ref(false)
const error = ref('')
const newSource = () => quoteDraftSource('sales-' + props.projectId, () => lines.value, value => { lines.value = value })
const source = shallowRef(newSource())

async function importQuote(event) {
  const file = event.target.files[0]
  event.target.value = ''
  if (!file || reading.value || props.busy) return
  reading.value = true
  error.value = ''
  try {
    const replacement = quoteDraftCSV(await readCSV(file))
    if (!await grid.value.flush()) throw new Error('请先完成当前单元格编辑。')
    lines.value = replacement
    source.value = newSource()
    generation.value++
  } catch (failure) { error.value = failure.message }
  finally { reading.value = false }
}

defineExpose({ flush: async () => !reading.value && await grid.value?.flush() })
</script>

<template>
  <div class="quote-draft-grid">
    <label>从 CSV 替换明细<input type="file" accept=".csv,text/csv" :disabled="busy || reading" @change="importQuote" /></label>
    <p>按项目、数量、单价三列排列，可直接从 Excel 粘贴，最多 100 行。</p>
    <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    <DataGrid :key="generation" ref="grid" :source="source" :read-only="busy" draft />
  </div>
</template>

<style scoped>
.quote-draft-grid { display: grid; gap: .45rem; min-width: 0; }
.quote-draft-grid label { display: flex; align-items: center; flex-wrap: wrap; gap: .5rem; }
.quote-draft-grid input[type="file"] { max-width: 100%; }
.quote-draft-grid p { margin: 0; }
</style>
