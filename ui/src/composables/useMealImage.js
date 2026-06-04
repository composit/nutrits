// ui/src/composables/useMealImage.js
import { ref } from 'vue'
import { requestMealImageUpload, uploadMealImage, describeMealImage } from '../services/api'

const ALLOWED_TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_BYTES = 5 * 1024 * 1024 // 5 MiB

export function useMealImage() {
  const file = ref(null)
  const previewUrl = ref('')
  const s3Key = ref('')
  const stage = ref('idle') // idle | uploading | describing | ready | error
  const error = ref('')

  const reset = () => {
    if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
    file.value = null
    previewUrl.value = ''
    s3Key.value = ''
    stage.value = 'idle'
    error.value = ''
  }

  /**
   * Select a file: validate, upload to S3, request a description.
   * Returns the description string (may be '' if describe failed but upload succeeded).
   */
  const selectFile = async (newFile, userText = '') => {
    reset()
    if (!ALLOWED_TYPES.includes(newFile.type)) {
      stage.value = 'error'
      error.value = 'Please choose a JPEG, PNG, or WebP image.'
      return ''
    }
    if (newFile.size > MAX_BYTES) {
      stage.value = 'error'
      error.value = 'Image must be under 5 MB.'
      return ''
    }

    file.value = newFile
    previewUrl.value = URL.createObjectURL(newFile)

    try {
      stage.value = 'uploading'
      const { s3_key, upload_url, required_headers } = await requestMealImageUpload({
        contentType: newFile.type,
        contentLength: newFile.size,
      })
      s3Key.value = s3_key
      await uploadMealImage(upload_url, required_headers, newFile)
    } catch (err) {
      stage.value = 'error'
      error.value = err.message || 'Upload failed. Try again.'
      return ''
    }

    try {
      stage.value = 'describing'
      const description = await describeMealImage({ s3Key: s3Key.value, userText })
      stage.value = 'ready'
      return description
    } catch (_err) {
      // Image was uploaded successfully; describe failure is non-fatal.
      stage.value = 'ready'
      error.value = "Couldn't auto-describe the photo — please describe it yourself."
      return ''
    }
  }

  return { file, previewUrl, s3Key, stage, error, selectFile, reset }
}
