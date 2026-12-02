const form=document.querySelector('#shorten');
const result=document.querySelector('#result');
const status=document.querySelector('#status');
form.addEventListener('submit',async event=>{
  event.preventDefault();status.textContent='';result.hidden=true;
  const data=new FormData(form);const body={url:data.get('url')};
  if(data.get('custom_alias'))body.custom_alias=data.get('custom_alias');
  if(data.get('expires_at'))body.expires_at=new Date(data.get('expires_at')).toISOString();
  const submit=form.querySelector('button[type="submit"]');submit.disabled=true;submit.textContent='Creating…';
  try{
    const response=await fetch('/api/v1/links',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
    const payload=await response.json();
    if(!response.ok)throw new Error(payload.error?.message||'Unable to create link.');
    const link=payload.data;result.replaceChildren();
    const label=document.createElement('p');label.className='result-label';label.textContent='Your short link is ready';
    const anchor=document.createElement('a');anchor.className='short-url';anchor.href=link.short_url;anchor.textContent=link.short_url;anchor.target='_blank';anchor.rel='noreferrer';
    const actions=document.createElement('div');actions.className='result-actions';
    const copy=document.createElement('button');copy.type='button';copy.textContent='Copy short link';copy.addEventListener('click',async()=>{try{await navigator.clipboard.writeText(link.short_url);copy.textContent='Copied!';}catch{status.textContent='Clipboard unavailable. Select and copy the link above.';}});
    const open=document.createElement('a');open.className='secondary';open.href=link.short_url;open.target='_blank';open.rel='noreferrer';open.textContent='Open link ↗';
    const original=document.createElement('button');original.type='button';original.className='secondary';original.textContent='Copy original URL';original.addEventListener('click',async()=>{try{await navigator.clipboard.writeText(link.original_url);original.textContent='Copied!';}catch{status.textContent='Clipboard unavailable.';}});
    actions.append(copy,open,original);result.append(label,anchor,actions);
    const note=document.createElement('p');note.className='management-note';note.textContent=`Save this management token now. It is shown only once: ${link.management_token}`;result.append(note);result.hidden=false;
  }catch(error){status.textContent=error.message||'Network error. Please try again.';}
  finally{submit.disabled=false;submit.textContent='Shorten URL ↗';}
});
