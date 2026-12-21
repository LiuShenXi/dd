import { computed, onMounted, ref } from 'vue'
import { getHomeProducts, type HomeProducts } from '@/api/homeProducts'
import { buildCarpoolProducts } from '@/constants/carpoolProducts'

/** 加载首页车次卡片；失败时保留待定卡片，不阻塞首页渲染。 */
export function useHomeProducts(options?: { includeRules?: boolean }) {
  const data = ref<HomeProducts | null>(null)
  const loading = ref(true)

  // 等到配置返回再展示，避免已隐藏的卡片和默认规则短暂出现。
  const products = computed(() => loading.value && !data.value ? [] : buildCarpoolProducts(data.value))

  async function load() {
    loading.value = true
    try {
      data.value = await getHomeProducts(options)
    } catch (error) {
      console.warn('Failed to load home products', error)
    } finally {
      loading.value = false
    }
  }

  onMounted(load)

  return { products, data, loading, reload: load }
}
